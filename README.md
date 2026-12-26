# <img src="https://avatars.githubusercontent.com/u/366723294" width="80" height="80" alt="Mice Framework logo"> Mice Framework

> **Status:** Early alpha (`v0.1.0-alpha.x`). APIs and module boundaries may change between releases.

Mice Framework (`go-mice`) is a modular Go framework for building backend services across REST, database, messaging, and streaming workloads—favoring explicit lifecycles and thin adapters over heavy code generation.

It combines dependency injection, environment-aware configuration, structured logging, lifecycle management, health checks, and versioned module releases with adapters for frameworks and services such as Gin, Beego, GORM, SQL databases, RabbitMQ, Kafka, and Kinesis. Start with the core module or compose only the integrations your application needs.


## Documentation

The Mice Framework maintains reference documentation in GitHub [wiki pages](https://github.com/go-mice/mice-framework/wiki) and `examples/` directory..

## Modules

| Module | Role | Status |
| --- | --- | --- |
| `core` | Lifecycle/DI wrapper (Fx), config (Viper), validation, provider-neutral structured logging (Zap by default), health checks | Active |
| `rest/gin` | Gin HTTP adapter with automatic route registration | Active |
| `rest/beego` | Beego v2 HTTP adapter sharing `core` conventions | Active |
| `db` | SQL / GORM integration | Planned |
| `mq` | Queue adapters (e.g., RabbitMQ) | Planned |
| `streams` | Event streaming adapters (Kafka, Kinesis) | Planned |

## Workspace & Local Development

Modules are developed independently inside a Go workspace:

```text
mice-framework/
├── go.work
├── core/
├── rest/
│   ├── gin/
│   └── beego/
└── examples/
```
When iterating locally across core and an adapter module, use a `replace` directive pointing to `../../core` in the adapter's `go.mod` (or manage via `go.work`), and run tests per module rather than from the workspace root.

## Logging

Applications depend on the framework contract, not on the default logging provider:

```go
import (
	"context"
	"time"

	"github.com/go-mice/mice-framework/core/module/logger"
)

func NewService(log logger.Logger) *Service {
	return &Service{
		log: log.Named("orders").WithoutCaller(),
	}
}

func (s *Service) Run(ctx context.Context) {
	s.log.Info(ctx, "order processed",
		logger.String("order_id", "ord-123"),
		logger.Duration("elapsed", time.Second),
	)
}
```

`logger.Logger` is supplied through Fx and can be replaced with `core.Decorate(func(logger.Logger) logger.Logger { ... })`. Structured values use `logger.Field`; Zap is only the internal default implementation and is not part of the framework's public logging API.
Each severity method accepts a `context.Context` and automatically uses the request logger installed by HTTP middleware, falling back to the injected logger outside a request.

## Continuous Integration Builds

CI builds are defined with [GitHub Actions workflows](.github/workflows).


## License

Mice Framework is released under version 2.0 of the [Apache License](https://www.apache.org/licenses/LICENSE-2.0).