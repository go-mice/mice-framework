package streamskafka

import (
	"context"
	"fmt"

	"github.com/segmentio/kafka-go"

	"github.com/go-mice/mice-framework/core/module/health"
)

type HealthChecker struct {
	cfg *Config
}

func NewHealthChecker(cfg *Config) *HealthChecker {
	return &HealthChecker{cfg: cfg}
}

func (h *HealthChecker) Name() string {
	return "kafka"
}

func (h *HealthChecker) Check(ctx context.Context) error {
	dialer := &kafka.Dialer{
		Timeout:  h.cfg.DialTimeout,
		ClientID: h.cfg.ClientID,
	}
	conn, err := dialer.DialContext(ctx, "tcp", h.cfg.Brokers[0])
	if err != nil {
		return fmt.Errorf("kafka broker %s unreachable: %w", h.cfg.Brokers[0], err)
	}
	return conn.Close()
}

var _ health.HealthChecker = (*HealthChecker)(nil)
