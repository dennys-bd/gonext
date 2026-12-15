package scaffold

import (
	"reflect"
	"slices"
	"testing"
)

func TestBunPins(t *testing.T) {
	tests := []struct {
		name    string
		graph   string
		want    []string
		wantErr bool
	}{
		{
			name: "pins bun and pgdialect to gonext's bun",
			graph: "e2e-app github.com/uptrace/bun@v1.3.0\n" +
				"e2e-app github.com/dennys-bd/gonext@v0.0.0-00010101000000-000000000000\n" +
				"github.com/dennys-bd/gonext@v0.0.0-00010101000000-000000000000 github.com/uptrace/bun@v1.2.18\n" +
				"github.com/uptrace/bun/dialect/pgdialect@v1.3.0 github.com/uptrace/bun@v1.3.0\n",
			want: []string{
				"github.com/uptrace/bun@v1.2.18",
				"github.com/uptrace/bun/dialect/pgdialect@v1.2.18",
			},
		},
		{
			name:  "published gonext version",
			graph: "app github.com/dennys-bd/gonext@v0.4.0\ngithub.com/dennys-bd/gonext@v0.4.0 github.com/uptrace/bun@v1.2.20\n",
			want: []string{
				"github.com/uptrace/bun@v1.2.20",
				"github.com/uptrace/bun/dialect/pgdialect@v1.2.20",
			},
		},
		{
			name:    "gonext does not require bun",
			graph:   "app github.com/dennys-bd/gonext@v0.4.0\n",
			wantErr: true,
		},
		{
			name:    "bun submodule is not bun",
			graph:   "github.com/dennys-bd/gonext@v0.4.0 github.com/uptrace/bun/dialect/pgdialect@v1.2.18\n",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BunPins(tt.graph, "postgres")
			if (err != nil) != tt.wantErr {
				t.Fatalf("BunPins() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("BunPins() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBunPins_PerDatabase(t *testing.T) {
	graph := "github.com/dennys-bd/gonext@v0.0.0 github.com/uptrace/bun@v1.2.18\n"
	for database, dialect := range map[string]string{"postgres": "pgdialect", "mysql": "mysqldialect", "sqlite": "sqlitedialect"} {
		got, err := BunPins(graph, database)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"github.com/uptrace/bun@v1.2.18", "github.com/uptrace/bun/dialect/" + dialect + "@v1.2.18"}
		if !slices.Equal(got, want) {
			t.Errorf("BunPins(%s) = %v, want %v", database, got, want)
		}
	}
}
