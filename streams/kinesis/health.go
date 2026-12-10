package streamskinesis

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kinesis"

	"github.com/go-mice/mice-framework/core/module/health"
)

type HealthChecker struct {
	client API
	cfg    *Config
}

func NewHealthChecker(client API, cfg *Config) *HealthChecker {
	return &HealthChecker{
		client: client,
		cfg:    cfg,
	}
}

func (h *HealthChecker) Name() string {
	return "kinesis"
}

func (h *HealthChecker) Check(ctx context.Context) error {
	_, err := h.client.DescribeStreamSummary(ctx, &kinesis.DescribeStreamSummaryInput{
		StreamName: aws.String(h.cfg.StreamName),
	})
	if err != nil {
		return fmt.Errorf("kinesis stream %q check failed: %w", h.cfg.StreamName, err)
	}
	return nil
}

var _ health.HealthChecker = (*HealthChecker)(nil)
