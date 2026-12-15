package generate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ResourceEditResult lists what EditResource wrote and what it left alone.
type ResourceEditResult struct {
	Created, Updated []string // root-relative slash paths
	Skipped          []SkippedFile
	Notes            []string // next steps the caller prints after "next: "
}

// EditResource applies spec to an existing resource of root's project and
// writes one migration. It writes nothing when validation, type-checking
// or any production anchor fails.
func EditResource(ctx context.Context, root string, spec ResourceEditSpec) (ResourceEditResult, error) {
	var result ResourceEditResult
	if err := checkDomain(root, spec.Domain); err != nil {
		return result, err
	}
	if spec.Empty() {
		return result, errNoEditOps
	}
	load, err := loadDomain(ctx, root, spec.Domain, nil, true)
	if err != nil {
		return result, compileError(spec.Domain, "does not compile; fix it before editing:", err)
	}
	res, err := resolveResource(load, spec.Name)
	var missingRow rowError
	if errors.As(err, &missingRow) {
		return result, fmt.Errorf("%w\nmake these edits by hand:\n\t%s", err, strings.Join(specHandEdits(spec), "\n\t"))
	}
	if err != nil {
		return result, err
	}
	ops, err := validateEdit(spec, res.fields)
	if err != nil {
		return result, err
	}
	if err := checkDialect(spec.Database, res.table, ops); err != nil {
		return result, err
	}
	overlay := map[string][]byte{}
	if len(ops.renames) > 0 {
		if overlay, err = applyEdits(load, renameEdits(load, res, ops.renames), nil); err != nil {
			return result, err
		}
		if load, err = loadDomain(ctx, root, spec.Domain, overlay, true); err != nil {
			return result, compileError(spec.Domain, "would not compile after the rename; nothing was written:", err)
		}
		if res, err = resolveResource(load, spec.Name); err != nil {
			return result, err
		}
	}
	run := newAnchorRun(load, res, ops)
	run.run()
	edits, skipped, err := run.result()
	if err != nil {
		return result, err
	}
	if overlay, err = applyEdits(load, edits, overlay); err != nil {
		return result, err
	}
	// Production only: an edited test that no longer compiles is
	// best-effort territory, left to make test.
	if _, err := loadDomain(ctx, root, spec.Domain, overlay, false); err != nil {
		return result, compileError(spec.Domain, "", err)
	}
	bru, err := editBruno(root, spec.Domain, res, ops, run.conflictWired)
	if err != nil {
		return result, err
	}
	body, err := renderEditMigration(res.table, ops)
	if err != nil {
		return result, err
	}

	migration, err := writeMigration(root, spec.Domain, editMigrationName(res.table, ops), body)
	if err != nil {
		return result, err
	}
	result.Created = append(result.Created, migration)
	if result.Updated, err = writeOverlay(load, overlay); err != nil {
		return result, err
	}
	if err := writeBruno(root, bru, &result); err != nil {
		return result, err
	}
	result.Skipped = slices.Concat(skipped, bru.skipped)
	result.Notes = editNotes(ops)
	return result, nil
}

// specHandEdits lists the field operations of spec for a developer to
// apply by hand when the resource cannot even be resolved.
func specHandEdits(spec ResourceEditSpec) []string {
	where := fmt.Sprintf("every layer of %s (entity, row, DTOs, mappings, service, tests)", spec.Name)
	var out []string
	for _, a := range spec.Add {
		out = append(out, fmt.Sprintf("add %s %s to %s", a.Name, a.Type, where))
	}
	for _, r := range spec.Remove {
		out = append(out, fmt.Sprintf("remove %s from %s", r.Name, where))
	}
	for _, r := range spec.Rename {
		out = append(out, fmt.Sprintf("rename %s to %s in %s", r.Old, r.New, where))
	}
	for _, r := range spec.Retype {
		out = append(out, fmt.Sprintf("change %s to %s in %s", r.Name, r.Type, where))
	}
	if len(out) == 0 {
		out = append(out, "restore the "+spec.Name+"Row struct the table name is read from")
	}
	return out
}

// compileError wraps a load failure; a non-empty what is said after
// backend/<domain>, an empty one is the post-edit verification.
func compileError(domain, what string, err error) error {
	var le loadError
	if !errors.As(err, &le) {
		return err
	}
	if what == "" {
		return fmt.Errorf("the edit would leave backend/%s not compiling; nothing was written:\n%s", domain, le.Error())
	}
	return fmt.Errorf("backend/%s %s\n%s", domain, what, le.Error())
}

// writeOverlay writes every edited Go file whose bytes changed and
// returns their relative paths, sorted.
func writeOverlay(load *domainLoad, overlay map[string][]byte) ([]string, error) {
	var updated []string
	for _, abs := range slices.Sorted(maps.Keys(overlay)) {
		data := overlay[abs]
		current, err := os.ReadFile(abs)
		if err != nil {
			return updated, err
		}
		if bytes.Equal(current, data) {
			continue
		}
		if err := os.WriteFile(abs, data, fileMode); err != nil {
			return updated, fmt.Errorf("writing %s: %w", load.byAbs[abs].rel, err)
		}
		updated = append(updated, load.byAbs[abs].rel)
	}
	slices.Sort(updated)
	return updated, nil
}

func writeBruno(root string, bru bruResult, result *ResourceEditResult) error {
	for _, rel := range bru.created {
		if err := writeExclusive(filepath.Join(root, filepath.FromSlash(rel)), bru.files[rel]); err != nil {
			return err
		}
		result.Created = append(result.Created, rel)
	}
	for _, rel := range bru.updated {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), bru.files[rel], fileMode); err != nil {
			return fmt.Errorf("writing %s: %w", rel, err)
		}
		result.Updated = append(result.Updated, rel)
	}
	return nil
}

func jsonKind(f resourceField) string {
	switch f.Type.Token {
	case "string", "time":
		return "string"
	case "bool":
		return "boolean"
	}
	return "number"
}

// editNotes are the next steps a run leaves to the developer: code the
// compiler will flag after a retype, and the frontend after a JSON change.
func editNotes(ops editOps) []string {
	var notes []string
	for _, rt := range ops.retypes {
		notes = append(notes, fmt.Sprintf("go build ./... — uses of %s outside the generated shape may need the new type", rt.to.Name))
	}
	for _, r := range ops.renames {
		notes = append(notes, fmt.Sprintf("pnpm typecheck in frontend/ — the JSON field %q is now %q", r.from.Camel, r.to.Camel))
	}
	for _, rt := range ops.retypes {
		if jsonKind(rt.from) != jsonKind(rt.to) {
			notes = append(notes, fmt.Sprintf("pnpm typecheck in frontend/ — the JSON field %q is now a %s", rt.to.Camel, jsonKind(rt.to)))
		}
	}
	return notes
}
