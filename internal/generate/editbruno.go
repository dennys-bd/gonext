package generate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	bruMethodRE = regexp.MustCompile(`(?m)^(get|post|put|patch|delete) \{\s*$`)
	bruURLRE    = regexp.MustCompile(`(?m)^\s*url:\s*\{\{baseUrl\}\}(/\S*)\s*$`)
	bruPropRE   = regexp.MustCompile(`^(\s*)"([^"]+)":\s*(.*?),?\s*$`)
)

// bruResult is what editBruno changes in docs/bruno/<domain>, by
// root-relative path; nothing is written yet.
type bruResult struct {
	files            map[string][]byte
	created, updated []string
	skipped          []SkippedFile
}

// editBruno edits the resource's requests in docs/bruno/<domain> and,
// when conflict is set, adds the (Conflict) request after the create
// happy path, shifting every later seq by one.
func editBruno(root, domain string, res resource, ops editOps, conflict bool) (bruResult, error) {
	out := bruResult{files: map[string][]byte{}}
	relDir := path.Join("docs", "bruno", domain)
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(relDir)))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("reading %s: %w", relDir, err)
	}
	contents := map[string]string{}
	var names []string
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".bru") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relDir), e.Name()))
		if err != nil {
			return out, err
		}
		contents[e.Name()] = string(data)
		names = append(names, e.Name())
	}
	slices.Sort(names)
	for _, name := range names {
		edited, reason := editBruRequest(contents[name], res, ops)
		if reason != "" {
			out.skipped = append(out.skipped, SkippedFile{Path: path.Join(relDir, name), Reason: reason})
			continue
		}
		if edited != contents[name] {
			contents[name] = edited
			out.files[path.Join(relDir, name)] = []byte(edited)
		}
	}
	if conflict {
		addConflictRequest(&out, relDir, res, contents, names)
	}
	for rel := range out.files {
		if !slices.Contains(out.created, rel) {
			out.updated = append(out.updated, rel)
		}
	}
	slices.Sort(out.updated)
	return out, nil
}

// editBruRequest edits one request when its URL is the resource's
// collection or one of its items; others come back unchanged.
func editBruRequest(content string, res resource, ops editOps) (string, string) {
	method := bruMethodRE.FindStringSubmatch(content)
	url := bruURLRE.FindStringSubmatch(content)
	if method == nil || url == nil {
		return content, ""
	}
	if p := url[1]; p != "/"+res.table && !strings.HasPrefix(p, "/"+res.table+"/") {
		return content, ""
	}
	if method[1] == "post" || method[1] == "put" {
		var reason string
		if content, reason = editBruBody(content, ops, method[1] == "put"); reason != "" {
			return "", reason
		}
	}
	return editBruAsserts(content, ops, method[1]), ""
}

func bruSample(f resourceField, updated bool) string {
	if updated {
		return f.Type.BruUpdated
	}
	return f.Type.BruSample
}

// editBruBody edits the flat JSON object of a body:json block; an empty
// object (the missing-field request) is left alone.
func editBruBody(content string, ops editOps, updated bool) (string, string) {
	lines := strings.Split(content, "\n")
	start := slices.Index(lines, "body:json {")
	if start < 0 || start+1 >= len(lines) || strings.TrimSpace(lines[start+1]) == "{}" {
		return content, ""
	}
	if strings.TrimSpace(lines[start+1]) != "{" {
		return "", "body:json is not a flat JSON object"
	}
	end := start + 2
	type prop struct{ indent, key, value string }
	var props []prop
	for ; end < len(lines) && strings.TrimSpace(lines[end]) != "}"; end++ {
		m := bruPropRE.FindStringSubmatch(lines[end])
		if m == nil {
			return "", "body:json is not a flat JSON object"
		}
		props = append(props, prop{indent: m[1], key: m[2], value: m[3]})
	}
	if end == len(lines) {
		return "", "body:json is not a flat JSON object"
	}
	indent := "    "
	if len(props) > 0 {
		indent = props[0].indent
	}
	for _, r := range ops.renames {
		for i := range props {
			if props[i].key == r.from.Camel {
				props[i].key = r.to.Camel
			}
		}
	}
	for _, rm := range ops.removes {
		props = slices.DeleteFunc(props, func(p prop) bool { return p.key == rm.field.Camel })
	}
	for _, rt := range ops.retypes {
		for i := range props {
			if props[i].key == rt.to.Camel {
				props[i].value = bruSample(rt.to, updated)
			}
		}
	}
	for _, a := range ops.adds {
		props = append(props, prop{indent: indent, key: a.field.Camel, value: bruSample(a.field, updated)})
	}
	var body []string
	for i, p := range props {
		line := p.indent + strconv.Quote(p.key) + ": " + p.value
		if i < len(props)-1 {
			line += ","
		}
		body = append(body, line)
	}
	return strings.Join(slices.Concat(lines[:start+2], body, lines[end:]), "\n"), ""
}

// editBruAsserts renames, retypes and drops the body.<field> assertions,
// and adds one per new field to the create and update happy paths.
func editBruAsserts(content string, ops editOps, method string) string {
	updated := method == "put"
	lines := strings.Split(content, "\n")
	fieldLine := func(line, camel string) bool {
		t := strings.TrimSpace(line)
		return strings.HasPrefix(t, "expect(") && regexp.MustCompile(`\bbody\.`+regexp.QuoteMeta(camel)+`\b`).MatchString(t)
	}
	var out []string
	for _, line := range lines {
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		drop := false
		for _, rm := range ops.removes {
			drop = drop || fieldLine(line, rm.field.Camel)
		}
		if drop {
			continue
		}
		for _, r := range ops.renames {
			if fieldLine(line, r.from.Camel) {
				line = regexp.MustCompile(`\bbody\.`+regexp.QuoteMeta(r.from.Camel)+`\b`).ReplaceAllString(line, "body."+r.to.Camel)
			}
		}
		for _, rt := range ops.retypes {
			if fieldLine(line, rt.to.Camel) {
				line = indent + bruExpect(rt.to, bruSample(rt.to, updated)) + ";"
			}
		}
		anchor := map[string]string{"post": "expect(body.createdAt)", "put": "expect(body.updatedAt)"}[method]
		if anchor != "" && strings.HasPrefix(strings.TrimSpace(line), anchor) {
			for _, a := range ops.adds {
				out = append(out, indent+bruExpect(a.field, bruSample(a.field, updated))+";")
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func addConflictRequest(out *bruResult, relDir string, res resource, contents map[string]string, names []string) {
	createName := "Create " + res.pascal + ".bru"
	create, ok := contents[createName]
	if !ok {
		return
	}
	conflictName := "Create " + res.pascal + " (Conflict).bru"
	if _, exists := contents[conflictName]; exists {
		out.skipped = append(out.skipped, SkippedFile{Path: path.Join(relDir, conflictName), Reason: "already exists"})
		return
	}
	m := brunoSeqRE.FindStringSubmatch(create)
	if m == nil {
		out.skipped = append(out.skipped, SkippedFile{Path: path.Join(relDir, createName), Reason: "no seq line"})
		return
	}
	createSeq, _ := strconv.Atoi(m[2])
	for _, name := range names {
		if sm := brunoSeqRE.FindStringSubmatch(contents[name]); sm != nil {
			if seq, _ := strconv.Atoi(sm[2]); seq > createSeq {
				contents[name] = setSeq(contents[name], seq+1)
				out.files[path.Join(relDir, name)] = []byte(contents[name])
			}
		}
	}
	rel := path.Join(relDir, conflictName)
	out.files[rel] = []byte(conflictRequest(create, strings.TrimSuffix(conflictName, ".bru"), createSeq+1))
	out.created = append(out.created, rel)
}

func setSeq(content string, seq int) string {
	loc := brunoSeqRE.FindStringSubmatchIndex(content)
	return content[:loc[4]] + strconv.Itoa(seq) + content[loc[5]:]
}

// conflictRequest is the create happy path posted again: same body,
// expecting 409, without the happy path's tests and scripts.
func conflictRequest(create, name string, seq int) string {
	lines := strings.Split(setSeq(create, seq), "\n")
	var out []string
	skipping := false
	for _, line := range lines {
		switch {
		case line == "tests {" || line == "script:post-response {":
			skipping = true
			continue
		case skipping && line == "}":
			skipping = false
			continue
		case skipping:
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "name: ") {
			line = "  name: " + name
		}
		if strings.HasPrefix(strings.TrimSpace(line), "res.status: eq ") {
			line = "  res.status: eq 409"
		}
		out = append(out, line)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
}
