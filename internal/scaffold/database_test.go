package scaffold

import "testing"

func TestParseDatabase(t *testing.T) {
	tests := []struct{ in, want, wantErr string }{
		{"", "postgres", ""},
		{"postgres", "postgres", ""},
		{"mysql", "mysql", ""},
		{"sqlite", "sqlite", ""},
		{"oracle", "", `unknown database "oracle": choose postgres, mysql or sqlite`},
	}
	for _, tt := range tests {
		got, err := ParseDatabase(tt.in)
		if tt.wantErr != "" {
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("ParseDatabase(%q): got error %v, want %q", tt.in, err, tt.wantErr)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("ParseDatabase(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestTokenReplacer(t *testing.T) {
	const src = "[PROJECT-NAME] [DATABASE] [DATABASE-URL] [DATABASE-URL-TEST]"
	tests := map[string]string{
		"postgres": "my-app postgres postgres://app:app@localhost:5432/app?sslmode=disable postgres://app:app@localhost:5432/app_test?sslmode=disable",
		"mysql":    "my-app mysql mysql://app:app@localhost:3306/app mysql://app:app@localhost:3306/app_test",
		"sqlite":   "my-app sqlite file:{{config_root}}/data/app.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate file:{{config_root}}/data/app_test.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate",
	}
	for database, want := range tests {
		if got := tokenReplacer("my-app", database).Replace(src); got != want {
			t.Errorf("%s:\n got %s\nwant %s", database, got, want)
		}
	}
}

func TestSkipsDatabasePath(t *testing.T) {
	tests := []struct {
		rel, database string
		want          bool
	}{
		{"docker-compose.yml", "postgres", false},
		{"docker-compose.yml", "mysql", false},
		{"docker-compose.yml", "sqlite", true},
		{"docker/postgres/initdb/create-test-db.sql", "mysql", true},
		{"docker/postgres/initdb/create-test-db.sql", "postgres", false},
		{"backend/main.go", "sqlite", false},
	}
	for _, tt := range tests {
		if got := skipsDatabasePath(tt.rel, tt.database); got != tt.want {
			t.Errorf("skipsDatabasePath(%q, %q) = %v, want %v", tt.rel, tt.database, got, tt.want)
		}
	}
}
