package scaffold

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
)

// ErrInvalidSlug is the sentinel error wrapped by ValidateSlug when a
// slug fails validation. Check with errors.Is.
var ErrInvalidSlug = errors.New("invalid slug")

var slugPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// reservedSlugs are the names no module can have and still be imported: the
// standard library's packages, and the words the go command gives a meaning.
var reservedSlugs = []string{
	"all", "arena", "bufio", "builtin", "bytes", "cmd", "cmp", "context",
	"crypto", "embed", "encoding", "errors", "expvar", "flag", "fmt", "go",
	"hash", "html", "image", "io", "iter", "log", "main", "maps", "math",
	"mime", "net", "os", "path", "plugin", "reflect", "regexp", "runtime",
	"slices", "sort", "std", "strconv", "strings", "structs", "sync",
	"syscall", "testing", "time", "tool", "unicode", "unique", "unsafe", "weak",
}

// ValidateSlug reports whether s is safe to use as a Go module path:
// lowercase letters, digits, and hyphens only, starting with a lowercase
// letter, and not a name Go reserves.
func ValidateSlug(s string) error {
	if !slugPattern.MatchString(s) {
		return fmt.Errorf("%w: %q must contain only lowercase letters, digits, and hyphens, and start with a lowercase letter", ErrInvalidSlug, s)
	}
	if slices.Contains(reservedSlugs, s) {
		return fmt.Errorf("%w: %q is a name Go reserves: choose another", ErrInvalidSlug, s)
	}
	return nil
}
