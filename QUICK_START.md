# Quick start

Requires Go 1.26.12 or newer.

The repository workspace links the local modules in [go.work](go.work). Run a single module's tests from its directory:

```bash
cd core
go test ./...
```

From the workspace root, test all workspace modules:

```bash
go test ./core/... ./rest/gin/... ./rest/beego/... \
  ./examples/core-only/... ./examples/rest-gin/... ./examples/rest-beego/... \
  ./db/gorm/... ./db/sql/... ./mq/memory/... ./mq/rabbitmq/... \
  ./streams/kafka/... ./streams/kinesis/...
```

For the HTTP changes only:

```bash
go test ./core/module/http/server/... ./rest/gin/... ./rest/beego/... \
  ./examples/rest-gin/... ./examples/rest-beego/...
```

To run an example:

```bash
cd examples/rest-gin
go run .
```

The workspace and examples use local framework modules. The public module paths
start with `github.com/go-mice/mice-framework/`, for example
`github.com/go-mice/mice-framework/core` and
`github.com/go-mice/mice-framework/rest/gin`. The previous
`github.com/go-mice/...` paths are no longer supported.

## Configuration

> An application registers exactly one root configuration. The framework
> loads, validates, and shares that object with all modules.

An application should define one canonical, typed configuration tree. The root
configuration contains the framework, adapter, and application-specific
sections through `mapstructure` tags:

```go
package config

import (
	coreconfig "github.com/go-mice/mice-framework/core/config"
	restgin "github.com/go-mice/mice-framework/rest/gin"
)

type Config struct {
	App      coreconfig.AppConfig `mapstructure:"app" validate:"required"`
	Server   restgin.ServerConfig `mapstructure:"server" validate:"required"`
	Greeting GreetingConfig       `mapstructure:"greeting" validate:"required"`
}

type GreetingConfig struct {
	Message string `mapstructure:"message" validate:"required"`
}
```

The corresponding YAML remains a single document:

```yaml
app:
  name: rest-gin
  env: prod

server:
  host: 127.0.0.1
  port: 8080

greeting:
  message: "Hello from go-mice rest-gin"
```

Register the root at application startup:

```go
func main() {
	core.Run(
		core.ProvideRootConfig[config.Config](),
		restgin.Module(),
		ping.Module(),
	)
}
```

The framework loads, binds, applies defaults, and validates this root object
once. Modules receive references to the canonical object or its sections:

```go
func NewService(cfg *config.Config, log logger.Logger) *Service {
	return &Service{cfg: cfg, logger: log}
}

func (s *Service) Ping(ctx context.Context) Response {
	return Response{
		App:     s.cfg.App.Name,
		Env:     s.cfg.App.Env,
		Message: s.cfg.Greeting.Message,
	}
}
```

Application modules do not register sections independently. The following
legacy pattern is intentionally no longer available:

```go
core.ProvideConfig[GreetingConfig]("greeting")
```

Configuration belongs to the application dependency graph, not to
`context.Context`. Context remains reserved for request or operation state such
as cancellation, deadlines, tracing, request IDs, and contextual logging.
Services should store references to configuration instead of copying individual
values into another ad hoc structure.

Application-specific configuration types belong in an application-owned package
such as `internal/config`, not in the framework's `core/config` package. Shared
framework or adapter schemas may remain in their corresponding modules, but
their values must ultimately point into the same canonical root.

The root can contain optional module sections. Use a pointer field when the
corresponding module is not always installed, and make the module constructor
fail explicitly if its required section is absent:

```go
Greeting *GreetingConfig `mapstructure:"greeting"`
```

Use `ProvideNamedConfig[T]` only for named instances backed by different paths
in that same root. It resolves references to the registered root and does not
perform another bind.

## HTTP handlers

Automatic handlers now implement one registration method instead of
`Version`, `Method`, `Path`, and `Handle` metadata methods:

```go
func (h *Handler) Register(r server.RouteRegistrar) server.RouteRegistrar {
    return r.Version("v1").GET("items/:id", h.get).
        POST("items", h.create)
}
```

Register the handler with `core.AsHTTPHandler`. Each `Version` applies to
subsequent routes and must be `vN`, `vN.M`, or `vN.M.P`, with numeric
components only. Invalid declarations fail application initialization. The
framework constructs `/api/v1/<app-name>/items/:id` by default;
`server.base_path` and `server.include_app_name` control the prefix. Use
`Unversioned().POST("/webhook", h.webhook)` for an explicitly unprefixed,
absolute route. `Method` supports the standard HTTP methods; the common verbs
also have named methods. Middleware can be passed after each handler.

Core composes middleware, resolves routes, handles tracing and access-log
fields, marshals JSON before committing, and logs returned errors. An
uncommitted response receives a generic 500 JSON with the request ID; a
committed response is never replaced. Engines retain their native router,
context, response-commit tracking and recovery.
`ctx.JSON` returns serialization or write errors; return those errors from the
handler. The separately injected manual `server.Router` remains available for
routes that do not use automatic registration.

## Framework version

The root `VERSION` file contains the framework's SemVer version without a `v`
prefix or build metadata. Pushes to `main` create the corresponding `v<VERSION>`
Git tag and module tags such as `core/v<VERSION>` and `rest/gin/v<VERSION>`.
Existing tags are never moved. Before a release, update `VERSION` and each
published module's core requirement to the same version. Major versions 2 and
above require versioned module paths.

Published versions are detected from Go build information and shown in the
banner automatically. Local builds read `VERSION` from the framework checkout
at runtime, so changing the file changes the displayed version without
recompiling. If the checkout cannot be located (for example with `-trimpath`)
or its `VERSION` is absent, local builds show `dev-mode`. Invalid files and
unexpected read errors are reported on standard error. The existing
`v0.1.0-alpha` tag predates this behavior; it is not changed.

An explicit version can still be injected when building an application:

```bash
version=$(cat VERSION)
cd examples/core-only
go build -ldflags="-X github.com/go-mice/mice-framework/core/version.Version=$version" .
```

The same `-ldflags` option applies to the REST examples and other binaries
using core. The application's configured `version` field remains separate.
