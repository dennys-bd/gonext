package doctor

import (
	"context"
	"errors"

	"github.com/dennys-bd/gonext/internal/generate"
	"github.com/dennys-bd/gonext/internal/openapi"
)

// generateCheck and openapiCheck are overridden in tests to avoid
// running wire and `go run` for real.
var (
	generateCheck = func(ctx context.Context, root string) error { return generate.RunAll(ctx, root, true) }
	openapiCheck  = openapi.Check
)

func checkGenerated(ctx context.Context, root string) error {
	return errors.Join(generateCheck(ctx, root), openapiCheck(ctx, root))
}
