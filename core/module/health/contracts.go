package health

import "context"

// HealthChecker is the readiness contract. Modules contribute one through
// core.AsHealthChecker and /health/ready aggregates them without knowing
// concrete implementations.
type HealthChecker interface {
	Name() string
	Check(ctx context.Context) error
}

// NonCritical can be implemented by a HealthChecker whose failure must not
// make the application unready. The overall status becomes DEGRADED instead
// and the endpoint still answers 200.
type NonCritical interface {
	NonCritical() bool
}
