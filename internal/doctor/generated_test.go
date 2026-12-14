package doctor

import (
	"context"
	"errors"
	"testing"
)

func fakeGenerated(t *testing.T, genErr, apiErr error) *int {
	t.Helper()
	origGen, origAPI := generateCheck, openapiCheck
	t.Cleanup(func() { generateCheck, openapiCheck = origGen, origAPI })
	calls := 0
	generateCheck = func(context.Context, string) error { calls++; return genErr }
	openapiCheck = func(context.Context, string) error { calls++; return apiErr }
	return &calls
}

func TestCheckGenerated(t *testing.T) {
	wireStale := errors.New("wire_gen.go is stale (run gonext generate)")
	apiStale := errors.New("docs/openapi.yaml is stale; run `gonext openapi`")

	t.Run("both fresh", func(t *testing.T) {
		calls := fakeGenerated(t, nil, nil)
		assertErr(t, checkGenerated(context.Background(), t.TempDir()), "")
		if *calls != 2 {
			t.Errorf("calls = %d, want 2", *calls)
		}
	})

	t.Run("both stale are joined", func(t *testing.T) {
		calls := fakeGenerated(t, wireStale, apiStale)
		err := checkGenerated(context.Background(), t.TempDir())
		if !errors.Is(err, wireStale) || !errors.Is(err, apiStale) {
			t.Fatalf("err = %v, want both stale errors", err)
		}
		if *calls != 2 {
			t.Errorf("calls = %d, want 2 (openapi checked even after wire failed)", *calls)
		}
	})
}
