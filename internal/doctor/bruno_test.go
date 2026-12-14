package doctor

import (
	"context"
	"slices"
	"testing"
)

const brunoDoc = `paths:
  /stubs:
    post:
      operationId: create-stub
  /stubs/{id}:
    get:
      operationId: get-stub
`

func bru(method, url string) string {
	return "meta {\n  name: X\n  type: http\n}\n\n" + method + " {\n  url: " + url + "\n  body: none\n}\n"
}

func TestParseBru(t *testing.T) {
	req, ok := parseBru([]byte(bru("get", "{{baseUrl}}/stubs/{{stubId}}?verbose=1")))
	if !ok {
		t.Fatal("parseBru: ok = false, want true")
	}
	if req.method != "GET" || !slices.Equal(req.segments, []string{"stubs", "{{stubId}}"}) {
		t.Errorf("parseBru = %+v, want GET [stubs {{stubId}}]", req)
	}
	if _, ok := parseBru([]byte("vars {\n  baseUrl: http://localhost\n}\n")); ok {
		t.Error("parseBru on a non-request file: ok = true, want false")
	}
}

func TestSegmentsMatch(t *testing.T) {
	tests := []struct {
		template, got []string
		want          bool
	}{
		{[]string{"stubs", "{id}"}, []string{"stubs", "{{stubId}}"}, true},
		{[]string{"stubs", "{id}"}, []string{"stubs", "does-not-exist"}, true},
		{[]string{"stubs", "{id}"}, []string{"stubs"}, false},
		{[]string{"stubs", "{id}"}, []string{"stubs", ""}, false},
		{[]string{"users", "me"}, []string{"users", "login"}, false},
	}
	for _, tt := range tests {
		if got := segmentsMatch(tt.template, tt.got); got != tt.want {
			t.Errorf("segmentsMatch(%v, %v) = %v, want %v", tt.template, tt.got, got, tt.want)
		}
	}
}

func TestCheckBruno(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{
			name: "every operation covered",
			files: map[string]string{
				"docs/bruno/example/Create Stub.bru": bru("post", "{{baseUrl}}/stubs"),
				"docs/bruno/example/Get Stub.bru":    bru("get", "{{baseUrl}}/stubs/{{stubId}}"),
			},
		},
		{
			name: "method mismatch is not coverage",
			files: map[string]string{
				"docs/bruno/example/Create Stub.bru": bru("post", "{{baseUrl}}/stubs"),
				"docs/bruno/example/Get Stub.bru":    bru("delete", "{{baseUrl}}/stubs/{{stubId}}"),
			},
			wantErr: "GET /stubs/{id} (get-stub)",
		},
		{
			name: "environments folder is skipped",
			files: map[string]string{
				"docs/bruno/example/Create Stub.bru": bru("post", "{{baseUrl}}/stubs"),
				"docs/bruno/environments/Local.bru":  bru("get", "{{baseUrl}}/stubs/1"),
			},
			wantErr: "GET /stubs/{id} (get-stub)",
		},
		{
			name:    "no collection at all",
			files:   map[string]string{},
			wantErr: "POST /stubs (create-stub)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "docs/openapi.yaml", brunoDoc)
			for rel, content := range tt.files {
				writeFile(t, root, rel, content)
			}
			assertErr(t, checkBruno(context.Background(), root), tt.wantErr)
		})
	}
}

func TestCheckBruno_MissingDocument(t *testing.T) {
	assertErr(t, checkBruno(context.Background(), t.TempDir()), "docs/openapi.yaml not found")
}
