package main

import "testing"

func TestParseInitArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    initArgs
		wantErr bool
	}{
		{name: "name only", args: []string{"my-app"}, want: initArgs{name: "my-app"}},
		{name: "name and path", args: []string{"my-app", "./x"}, want: initArgs{name: "my-app", path: "./x"}},
		{name: "agents after positionals", args: []string{"my-app", "--agents=claude,cursor"}, want: initArgs{name: "my-app", agents: "claude,cursor", agentsSet: true}},
		{name: "agents before positionals", args: []string{"--agents=none", "my-app"}, want: initArgs{name: "my-app", agents: "none", agentsSet: true}},
		{name: "database", args: []string{"my-app", "--database=sqlite"}, want: initArgs{name: "my-app", database: "sqlite", databaseSet: true}},
		{name: "both flags", args: []string{"--database=mysql", "my-app", "--agents=none"}, want: initArgs{name: "my-app", agents: "none", agentsSet: true, database: "mysql", databaseSet: true}},
		{name: "unknown flag errors", args: []string{"my-app", "--bogus"}, wantErr: true},
		{name: "malformed agents flag errors", args: []string{"--agents"}, wantErr: true},
		{name: "malformed database flag errors", args: []string{"--database"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInitArgs(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseInitArgs(%v): expected error, got nil", tt.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseInitArgs(%v): unexpected error: %v", tt.args, err)
			}
			if got != tt.want {
				t.Errorf("parseInitArgs(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}
