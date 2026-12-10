# Quick start

Requires Go 1.26.12 or newer.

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

The workspace and examples use local framework modules. The public module paths
start with `github.com/go-mice/mice-framework/`, for example
`github.com/go-mice/mice-framework/core` and
`github.com/go-mice/mice-framework/rest/gin`. The previous
`github.com/go-mice/...` paths are no longer supported.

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
