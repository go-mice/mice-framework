package server

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/go-mice/mice-framework/core/module/health"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type fakeCheck struct {
	name        string
	fn          func(context.Context) error
	nonCritical bool
}

func (f fakeCheck) Name() string                    { return f.name }
func (f fakeCheck) Check(ctx context.Context) error { return f.fn(ctx) }
func (f fakeCheck) NonCritical() bool               { return f.nonCritical }

func ok(context.Context) error { return nil }

func TestReadinessNoCheckers(t *testing.T) {
	code, resp := Readiness(context.Background(), logger.Nop(), nil)
	if code != http.StatusOK || resp.Status != StatusUp || resp.Checks != nil {
		t.Fatalf("got %d %+v", code, resp)
	}
}

func TestReadinessCriticalFailureHidesError(t *testing.T) {
	code, resp := Readiness(context.Background(), logger.Nop(), []health.HealthChecker{
		fakeCheck{name: "db", fn: func(context.Context) error { return errors.New("password=secret") }},
		fakeCheck{name: "mq", fn: ok},
	})
	if code != http.StatusServiceUnavailable || resp.Status != StatusDown {
		t.Fatalf("got %d %+v", code, resp)
	}
	if resp.Checks["db"].Error != "check failed" || resp.Checks["mq"].Status != StatusUp {
		t.Fatalf("checks: %+v", resp.Checks)
	}
}

func TestReadinessNonCriticalDegrades(t *testing.T) {
	code, resp := Readiness(context.Background(), logger.Nop(), []health.HealthChecker{
		fakeCheck{name: "cache", nonCritical: true, fn: func(context.Context) error { return errors.New("x") }},
	})
	if code != http.StatusOK || resp.Status != StatusDegraded || resp.Checks["cache"].Status != StatusDown {
		t.Fatalf("got %d %+v", code, resp)
	}
}

func TestReadinessPanicAndTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	code, resp := Readiness(ctx, logger.Nop(), []health.HealthChecker{
		fakeCheck{name: "boom", fn: func(context.Context) error { panic("x") }},
		fakeCheck{name: "slow", fn: func(c context.Context) error { <-time.After(time.Minute); return nil }},
		fakeCheck{name: "dup", fn: ok},
		fakeCheck{name: "dup", fn: ok},
		fakeCheck{name: "", fn: ok},
	})
	if code != http.StatusServiceUnavailable {
		t.Fatalf("code %d", code)
	}
	for _, n := range []string{"boom", "slow", "dup", "dup-2", "component-4"} {
		if _, found := resp.Checks[n]; !found {
			t.Errorf("missing %q in %+v", n, resp.Checks)
		}
	}
	if resp.Checks["boom"].Status != StatusDown || resp.Checks["slow"].Status != StatusDown {
		t.Errorf("%+v", resp.Checks)
	}
}
