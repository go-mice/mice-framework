package dbsql

import (
	"context"
	stdsql "database/sql"
	"fmt"

	"github.com/go-mice/mice-framework/core/module/health"
)

type HealthChecker struct {
	db  *stdsql.DB
	cfg *Config
}

func NewHealthChecker(db *stdsql.DB, cfg *Config) *HealthChecker {
	return &HealthChecker{
		db:  db,
		cfg: cfg,
	}
}

func (h *HealthChecker) Name() string {
	return "sql-db"
}

func (h *HealthChecker) Check(ctx context.Context) error {
	pingCtx, cancel := context.WithTimeout(ctx, h.cfg.PingTimeout)
	defer cancel()
	if err := h.db.PingContext(pingCtx); err != nil {
		return fmt.Errorf("sql-db ping failed: %w", err)
	}
	return nil
}

var _ health.HealthChecker = (*HealthChecker)(nil)
