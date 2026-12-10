package dbgorm

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/go-mice/mice-framework/core/module/health"
)

type HealthChecker struct {
	db  *gorm.DB
	cfg *Config
}

func NewHealthChecker(db *gorm.DB, cfg *Config) *HealthChecker {
	return &HealthChecker{
		db:  db,
		cfg: cfg,
	}
}

func (h *HealthChecker) Name() string {
	return "gorm-db"
}

func (h *HealthChecker) Check(ctx context.Context) error {
	sqlDB, err := h.db.DB()
	if err != nil {
		return fmt.Errorf("gorm-db unwrap failed: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, h.cfg.PingTimeout)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		return fmt.Errorf("gorm-db ping failed: %w", err)
	}
	return nil
}

var _ health.HealthChecker = (*HealthChecker)(nil)
