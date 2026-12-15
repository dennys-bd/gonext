package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/dennys-bd/gonext/core/auth"
	"github.com/dennys-bd/gonext/core/httpauth"
	"github.com/dennys-bd/gonext/core/httpx"
	"github.com/labstack/echo/v4"
)

// noopResolver stands in for an identity provider that knows no session.
type noopResolver struct{}

func (noopResolver) Resolve(context.Context, string) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrUnauthenticated
}

func TestNewHumaAPI_PublishesSecurityScheme(t *testing.T) {
	humaAPI := NewHumaAPI(echo.New(), noopResolver{}, httpauth.DefaultConfig(), discardLogger())

	scheme, ok := humaAPI.OpenAPI().Components.SecuritySchemes[auth.SchemeName]
	if !ok {
		t.Fatalf("expected a %q security scheme in the OpenAPI document", auth.SchemeName)
	}
	if scheme.Type != "apiKey" || scheme.In != "cookie" || scheme.Name != auth.DefaultCookieName {
		t.Errorf("unexpected scheme: %+v", scheme)
	}
}

func TestNewServer_EnforcesDeclaredSecurity(t *testing.T) {
	e, humaAPI, err := NewServer(discardLogger(), noopResolver{}, httpauth.DefaultConfig(), testConfig("test", 40))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	httpx.Register(humaAPI, huma.Operation{
		OperationID: "guarded",
		Method:      http.MethodGet,
		Path:        "/guarded",
		Security:    auth.Required(),
	}, func(*httpx.Ctx, *struct{}) (*struct{}, error) { return nil, nil })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/guarded", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without a cookie, got %d: %s", rec.Code, rec.Body.String())
	}
}
