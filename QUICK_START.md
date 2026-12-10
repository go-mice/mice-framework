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

The core contracts live under `github.com/go-mice/core/module/http/server`, `module/streams`, `module/mq`, and `module/db`. The old `core/contracts` import paths are no longer supported.

The adapter modules use local placeholders and replacements during the internal alpha-to-beta transition; external consumption is not yet validated.

## Framework version

The root `VERSION` file contains the framework's SemVer version without a `v`
prefix. Pushes to `main` create the corresponding `v<VERSION>` Git tag if it
does not already exist; existing tags are never moved. Change `VERSION` before
publishing a new version.

Local builds without version injection report `dev`. To inject the version into
the banner and startup logs when building an application, run from the
repository root:

```bash
version=$(cat VERSION)
cd examples/core-only
go build -ldflags="-X github.com/go-mice/core/version.Version=$version" .
```

The same `-ldflags` option applies to the REST examples and other binaries
using core. The `mice_version` startup log field is distinct from the
application's configured `version` field.
