# Beego REST adapter

This module exposes Mice HTTP contracts through Beego while keeping framework-specific
details outside the public package.

```text
.
├── config.go
├── engine.go
├── module.go
├── server.go
└── internal/
    └── adapter/
        ├── context.go
        ├── engine.go
        ├── health.go
        ├── middleware.go
        └── router.go
```

- `config.go` defines and binds server configuration.
- `engine.go` is the public engine construction boundary.
- `module.go` registers the adapter with Mice dependency injection.
- `server.go` owns the listener and application lifecycle.
- `internal/adapter` translates Beego types to the shared Mice HTTP contracts.

Add new Beego-only integration behavior under `internal/adapter`. Keep public API and
dependency wiring in the root package.
