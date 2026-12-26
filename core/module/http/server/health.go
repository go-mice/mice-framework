package server

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-mice/mice-framework/core/module/health"
	"github.com/go-mice/mice-framework/core/module/logger"
)

const (
	StatusUp       = "UP"
	StatusDown     = "DOWN"
	StatusDegraded = "DEGRADED"

	// ReadinessTimeout bounds the whole readiness evaluation.
	ReadinessTimeout = 5 * time.Second
)

type ComponentHealth struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type ReadinessResponse struct {
	Status string                     `json:"status"`
	Checks map[string]ComponentHealth `json:"checks,omitempty"`
}

// Readiness runs every checker concurrently under a shared timeout. Errors are
// only logged; the payload carries a generic reason so no secrets leak.
// Overall status: DOWN (503) if a critical check fails, DEGRADED (200) if only
// non-critical checks fail, UP (200) otherwise, including with no checkers.
func Readiness(ctx context.Context, log logger.Logger, checks []health.HealthChecker) (int, ReadinessResponse) {
	ctx, cancel := context.WithTimeout(ctx, ReadinessTimeout)
	defer cancel()

	active := make([]health.HealthChecker, 0, len(checks))
	for _, c := range checks {
		if c != nil {
			active = append(active, c)
		}
	}
	response := ReadinessResponse{Status: StatusUp}
	if len(active) == 0 {
		return http.StatusOK, response
	}

	type result struct {
		name     string
		err      error
		critical bool
	}
	results := make([]result, len(active))
	var wg sync.WaitGroup
	for i, c := range active {
		wg.Add(1)
		go func(i int, c health.HealthChecker) {
			defer wg.Done()
			r := result{name: c.Name(), critical: true}
			if nc, ok := c.(health.NonCritical); ok && nc.NonCritical() {
				r.critical = false
			}
			r.err = safeCheck(ctx, c)
			results[i] = r
		}(i, c)
	}
	wg.Wait()

	response.Checks = make(map[string]ComponentHealth, len(active))
	status := http.StatusOK
	used := make(map[string]int, len(active))
	for i, r := range results {
		name := r.name
		if name == "" {
			name = fmt.Sprintf("component-%d", i)
		}
		if n := used[name]; n > 0 {
			used[name]++
			name = fmt.Sprintf("%s-%d", name, n+1)
		} else {
			used[name] = 1
		}
		if r.err == nil {
			response.Checks[name] = ComponentHealth{Status: StatusUp}
			continue
		}
		log.Error(ctx, "readiness check failed", logger.String("check", name), logger.Bool("critical", r.critical), logger.Error(r.err))
		response.Checks[name] = ComponentHealth{Status: StatusDown, Error: "check failed"}
		if r.critical {
			response.Status = StatusDown
			status = http.StatusServiceUnavailable
		} else if response.Status == StatusUp {
			response.Status = StatusDegraded
		}
	}
	return status, response
}

// safeCheck converts panics and context expiry into errors so a misbehaving
// checker can neither crash the handler nor block it past the deadline.
func safeCheck(ctx context.Context, c health.HealthChecker) error {
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("check panicked: %v", r)
			}
		}()
		done <- c.Check(ctx)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
