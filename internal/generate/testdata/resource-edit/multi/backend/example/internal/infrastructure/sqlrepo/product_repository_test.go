package sqlrepo_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"golden-app/backend/example/domain"
	"golden-app/backend/example/internal/infrastructure/sqlrepo"
	"golden-app/backend/internal/database/dbtest"
)

func testProduct(id string, at time.Time) domain.Product {
	row := domain.Product{
		ID:        id,
		Name:      "demo",
		Price:     int64(42),
		Sku:       "demo",
		CreatedAt: at,
		UpdatedAt: at,
	}
	row.Sku += "-" + id
	return row
}

func sameProduct(a, b domain.Product) bool {
	return a.ID == b.ID &&
		a.Name == b.Name &&
		a.Price == b.Price &&
		a.Sku == b.Sku &&
		a.CreatedAt.Equal(b.CreatedAt) &&
		a.UpdatedAt.Equal(b.UpdatedAt)
}

func TestProductRepository_CreateAndGet(t *testing.T) {
	db, _ := dbtest.New(t)
	repo := sqlrepo.NewProductRepository(db)
	ctx := context.Background()
	product := testProduct("product-1", time.Now().UTC().Truncate(time.Microsecond))

	if err := repo.Create(ctx, product); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Get(ctx, product.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !sameProduct(got, product) {
		t.Fatalf("expected %+v, got %+v", product, got)
	}
}

func TestProductRepository_GetNotFound(t *testing.T) {
	db, _ := dbtest.New(t)
	repo := sqlrepo.NewProductRepository(db)

	_, err := repo.Get(context.Background(), "does-not-exist")
	if !errors.Is(err, domain.ErrProductNotFound) {
		t.Fatalf("expected ErrProductNotFound, got %v", err)
	}
}

func TestProductRepository_List(t *testing.T) {
	db, _ := dbtest.New(t)
	repo := sqlrepo.NewProductRepository(db)
	ctx := context.Background()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	older := testProduct("product-a", base)
	newer := testProduct("product-c", base.Add(time.Hour))
	newerLowerID := testProduct("product-b", base.Add(time.Hour))
	for _, product := range []domain.Product{older, newer, newerLowerID} {
		if err := repo.Create(ctx, product); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	all, err := repo.List(ctx, 10, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 3 || !sameProduct(all[0], newerLowerID) || !sameProduct(all[1], newer) || !sameProduct(all[2], older) {
		t.Fatalf("expected newest first then by id, got %+v", all)
	}

	page, err := repo.List(ctx, 1, 1)
	if err != nil {
		t.Fatalf("list page: %v", err)
	}
	if len(page) != 1 || !sameProduct(page[0], newer) {
		t.Fatalf("expected [%+v], got %+v", newer, page)
	}

	past, err := repo.List(ctx, 10, 5)
	if err != nil {
		t.Fatalf("list past the end: %v", err)
	}
	if past == nil || len(past) != 0 {
		t.Fatalf("expected an empty, non-nil slice, got %+v", past)
	}
}

func TestProductRepository_Update(t *testing.T) {
	db, _ := dbtest.New(t)
	repo := sqlrepo.NewProductRepository(db)
	ctx := context.Background()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	product := testProduct("product-1", at)
	if err := repo.Create(ctx, product); err != nil {
		t.Fatalf("create: %v", err)
	}

	updated, err := repo.Update(ctx, domain.Product{
		ID:        product.ID,
		Name:      "demo-updated",
		Price:     int64(43),
		Sku:       "demo-updated",
		UpdatedAt: at.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "demo-updated" || updated.Price != int64(43) || updated.Sku != "demo-updated" {
		t.Fatalf("expected the fields replaced, got %+v", updated)
	}
	if !updated.CreatedAt.Equal(at) || !updated.UpdatedAt.Equal(at.Add(time.Hour)) {
		t.Fatalf("expected CreatedAt kept and UpdatedAt replaced, got %+v", updated)
	}
}

func TestProductRepository_UpdateNotFound(t *testing.T) {
	db, _ := dbtest.New(t)
	repo := sqlrepo.NewProductRepository(db)

	_, err := repo.Update(context.Background(), testProduct("does-not-exist", time.Now().UTC()))
	if !errors.Is(err, domain.ErrProductNotFound) {
		t.Fatalf("expected ErrProductNotFound, got %v", err)
	}
}

func TestProductRepository_Delete(t *testing.T) {
	db, _ := dbtest.New(t)
	repo := sqlrepo.NewProductRepository(db)
	ctx := context.Background()
	product := testProduct("product-1", time.Now().UTC().Truncate(time.Microsecond))
	if err := repo.Create(ctx, product); err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := repo.Delete(ctx, product.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := repo.Delete(ctx, product.ID); !errors.Is(err, domain.ErrProductNotFound) {
		t.Fatalf("expected ErrProductNotFound after delete, got %v", err)
	}
}

func TestProductRepository_CreateConflict(t *testing.T) {
	db, _ := dbtest.New(t)
	repo := sqlrepo.NewProductRepository(db)
	ctx := context.Background()
	at := time.Now().UTC().Truncate(time.Microsecond)
	first := testProduct("product-1", at)
	dup := testProduct("product-2", at)
	dup.Sku = first.Sku
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.Create(ctx, dup); !errors.Is(err, domain.ErrProductConflict) {
		t.Fatalf("expected ErrProductConflict, got %v", err)
	}
}
