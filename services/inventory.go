package services

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// maxFilterLength bounds a free-text filter so a huge term cannot force a slow
// pattern scan.
const maxFilterLength = 100

// MaterialFilters narrows the warehouse list by material name.
type MaterialFilters struct {
	Q string `json:"q"`
}

// Materials lists the tenant's raw materials, newest names last.
func Materials(ctx context.Context, tenantID uuid.UUID, filters MaterialFilters) ([]models.RawMaterial, error) {
	query := model.Query[models.RawMaterial]().WhereEq("tenant_id", tenantID)
	if term := boundedFilter(filters.Q); term != "" {
		query = query.WhereLike("name", "%"+escapeLike(term)+"%", false)
	}

	materials, err := query.OrderBy("name").Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("list raw materials: %w", err)
	}

	return materials, nil
}

// boundedFilter trims a user filter and caps it at maxFilterLength bytes on a
// rune boundary, so services share one limit for their lookup terms.
func boundedFilter(term string) string {
	term = strings.TrimSpace(term)
	if len(term) <= maxFilterLength {
		return term
	}
	cut := 0
	for i := range term {
		if i > maxFilterLength {
			break
		}
		cut = i
	}

	return term[:cut]
}

// Material reads one tenant raw material, or a not-found error.
func Material(ctx context.Context, tenantID, materialID uuid.UUID) (models.RawMaterial, error) {
	return model.Query[models.RawMaterial]().WhereEq("tenant_id", tenantID).Find(ctx, materialID)
}

// Movements returns the stock ledger of one raw material, newest first.
func Movements(ctx context.Context, tenantID, materialID uuid.UUID) ([]models.StockMovement, error) {
	return db.Select[models.StockMovement](ctx,
		"select * from stock_movements where tenant_id = ? and raw_material_id = ? order by created_at desc limit 100",
		tenantID, materialID,
	)
}

// MaterialsBelowAlert returns the materials at or under their alert threshold,
// most critical first, capped so a dashboard card stays readable.
func MaterialsBelowAlert(ctx context.Context, tenantID uuid.UUID, limit int) ([]models.RawMaterial, error) {
	materials, err := db.Select[models.RawMaterial](ctx,
		`select * from raw_materials
where tenant_id = ? and current_stock <= min_stock_alert
order by current_stock - min_stock_alert
limit ?`, tenantID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list materials below alert: %w", err)
	}

	return materials, nil
}
