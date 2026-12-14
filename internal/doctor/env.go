package doctor

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/dennys-bd/gonext/internal/project"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// runFunc runs name in dir and returns its stdout; overridden in tests.
var runFunc = func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	return cmd.Output()
}

type toolProbe struct {
	name   string
	argv   []string
	prefix string
}

var toolProbes = []toolProbe{
	{name: "go", argv: []string{"go", "env", "GOVERSION"}, prefix: "go"},
	{name: "pnpm", argv: []string{"pnpm", "--version"}},
}

func checkGitHooks(ctx context.Context, root string) error {
	out, err := runFunc(ctx, root, "git", "rev-parse", "--git-path", "hooks")
	if err != nil {
		return fmt.Errorf("git not found or not a git repository: %w", err)
	}
	hooks := strings.TrimSpace(string(out))
	if !filepath.IsAbs(hooks) {
		hooks = filepath.Join(root, hooks)
	}
	data, err := os.ReadFile(filepath.Join(hooks, "pre-commit"))
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("no pre-commit hook")
	}
	if err != nil {
		return fmt.Errorf("reading pre-commit hook: %w", err)
	}
	if !bytes.Contains(data, []byte("lefthook")) {
		return errors.New("pre-commit hook is not lefthook's")
	}
	return nil
}

func checkToolchain(ctx context.Context, root string) error {
	pins, err := readToolPins(filepath.Join(root, "mise.toml"))
	if err != nil {
		return err
	}
	var problems []string
	for _, p := range toolProbes {
		pin := pins[p.name]
		if pin == "" || pin == "latest" {
			continue
		}
		out, err := runFunc(ctx, root, p.argv[0], p.argv[1:]...)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: not runnable (%v)", p.name, err))
			continue
		}
		found := strings.TrimPrefix(strings.TrimSpace(string(out)), p.prefix)
		if !versionMatches(pin, found) {
			problems = append(problems, fmt.Sprintf("%s: pinned %s, found %s", p.name, pin, found))
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func versionMatches(pin, found string) bool {
	return found == pin || strings.HasPrefix(found, pin+".")
}

// readToolPins reads only the [tools] table of mise.toml, line by line:
// gonext has no TOML dependency and needs nothing else from the file.
func readToolPins(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("reading mise.toml: %w", err)
	}
	defer f.Close()

	pins := map[string]string{}
	inTools := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inTools = line == "[tools]"
			continue
		}
		if !inTools {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value, _, _ = strings.Cut(value, "#")
		pins[strings.Trim(strings.TrimSpace(key), `"`)] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading mise.toml: %w", err)
	}
	return pins, nil
}

const dbPingTimeout = 3 * time.Second

func checkDatabase(ctx context.Context, root string) error {
	cfg, err := project.Load(root)
	if err != nil {
		return err
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(ctx, dbPingTimeout)
	defer cancel()

	switch cfg.Database {
	case "mysql":
		return pingMySQL(ctx, dsn)
	case "sqlite":
		return checkSQLiteFile(dsn)
	}
	return pingPostgres(ctx, dsn)
}

func pingPostgres(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	var parseErr *pgconn.ParseConfigError
	if errors.As(err, &parseErr) {
		// pgx redacts the password only on a best-effort basis; never echo the string.
		return errors.New("DATABASE_URL is not a valid connection string")
	}
	if err != nil {
		return fmt.Errorf("connecting to DATABASE_URL: %w", err)
	}
	defer conn.Close(context.Background())
	if err := conn.Ping(ctx); err != nil {
		return fmt.Errorf("pinging DATABASE_URL: %w", err)
	}
	return nil
}

func pingMySQL(ctx context.Context, dsn string) error {
	cfg, err := mysqlConfig(dsn)
	if err != nil {
		return errors.New("DATABASE_URL is not a valid connection string")
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return errors.New("DATABASE_URL is not a valid connection string")
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("pinging DATABASE_URL: %w", err)
	}
	return nil
}

// mysqlConfig mirrors the generated project's connect_mysql.go: a mysql://
// URL or the driver's native DSN.
func mysqlConfig(dsn string) (*mysql.Config, error) {
	if !strings.HasPrefix(dsn, "mysql://") {
		return mysql.ParseDSN(dsn)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, err
	}
	native := "tcp(" + u.Host + ")" + u.Path
	if u.RawQuery != "" {
		native += "?" + u.RawQuery
	}
	cfg, err := mysql.ParseDSN(native)
	if err != nil {
		return nil, err
	}
	// The driver's DSN never percent-decodes credentials, so they come from the URL.
	cfg.User = u.User.Username()
	cfg.Passwd, _ = u.User.Password()
	return cfg, nil
}

// checkSQLiteFile checks only that the database file's directory exists and
// is writable, which keeps the SQLite driver out of the CLI.
func checkSQLiteFile(dsn string) error {
	path, _, _ := strings.Cut(strings.TrimPrefix(dsn, "file:"), "?")
	if path == "" || path == ":memory:" {
		return errors.New("DATABASE_URL names no SQLite file")
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("SQLite directory %s does not exist", dir)
	}
	probe, err := os.CreateTemp(dir, ".gonext-doctor-*")
	if err != nil {
		return fmt.Errorf("SQLite directory %s is not writable", dir)
	}
	probe.Close()
	return os.Remove(probe.Name())
}
