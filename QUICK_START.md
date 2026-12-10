# Quick start

The repository workspace links the local modules in [go.work](go.work). Run a single module's tests from its directory:

```bash
cd core
go test ./...
```

From the workspace root, run the focused multi-module test command in [README.md](README.md#running-tests). To run an example:

```bash
cd examples/rest-gin
go run .
```

The core contracts live under `github.com/go-mice/core/module/http/server`, `module/streams`, `module/mq`, and `module/db`. The old `core/contracts` import paths are no longer supported.

The adapter modules use local placeholders and replacements during the internal alpha-to-beta transition; external consumption is not yet validated.
