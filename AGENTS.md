# Laravel Go packages by Momotombo Devs

A repository of Laravel Go packages. Each package is its own Go module in a top-level directory (`zipstream/`, `pdfmerger/`, ...), with the module path `github.com/momotombodevs/laravel-go/<dir>`, so an application installs only the ones it needs with `go get` and activates one by adding it to `Packages` in `bootstrap/app.go`.

The package guide is https://laravel.com/go/docs/packages. The framework's docs for the exact version these modules use are in Go's module cache at `$(go env GOMODCACHE)/go.laravel.com@v<version>/docs/`; read those, and `go doc go.laravel.com/<package>`, instead of answering from memory, because the framework is young and changes between minor versions.

**Check:** `make check` (`go mod tidy -diff`, golangci-lint with gofumpt and goimports, `go test -race`, govulncheck, in every module), or `make check MODULE=zipstream` for one.
**Fast check:** `make check-fast` (go vet and `go test`), with the same `MODULE=`.

The tools are Go tools in `tools/go.mod`, run with `go tool -modfile=tools/go.mod <tool>`; nothing is installed on the machine. Every module is built on its own (`GOWORK=off`), the way an application that installs it builds it.

## Layout of a package

- `go.mod`: `module github.com/momotombodevs/laravel-go/<dir>`, the same `go` line and `go.laravel.com` version as every other module. No `replace` directives.
- `<dir>.go`: the package type with `New(configure ...func(cfg *Config))`, its `Register(app *laravel.Registrar) error`, and `From(ctx context.Context)` when applications reach its service from a handler, job, or command. `Register` only reads settings and wires parts in; logic lives in the other files.
- `config.go`: the `Config` struct, read from `<PREFIX>_*` environment variables at the top of `Register`, then changed by the `configure` functions passed to `New`.
- One file per concept the package exposes, named after it. Code that has no Laravel types stays free of them, so it also works outside an application.
- `views/` and `public/`, embedded with `//go:embed` and registered with `app.Views` and `app.Assets`, when the package renders HTML.
- `*_test.go` in the external `<name>_test` package, with a `newApp(t, with ...laraveltest.Option)` helper in `helpers_test.go` that passes `laravel.Options{Packages: ...}` to `laraveltest.New`.
- `README.md`, `CHANGELOG.md` (an `## Unreleased` section on top) and `LICENSE.md`, and a row in the root `README.md` table.

## Rules

- Prefix everything a package puts in an application's shared namespaces with its Go package name: environment variables (`ZIPSTREAM_`, `CHUNKUPLOAD_`), route names (`zipstream.download`), URLs (`/zipstream/...`), commands (`zipstream:...`), tables (`zipstream_...`), view and asset namespaces, feature flags, and seeders. An application installs many packages and these names collide.
- `Register` may run more than once on the same value: assign settings and lists, never append to what an earlier call left.
- Return an error from `Register` for a setting that can't work, naming the variable to fix, so the application fails at startup instead of on a request.
- Applications run their own options after every package and may override anything a package adds. Design defaults to be overridden, not enforced.
- Dependencies: the standard library and `go.laravel.com` first. A third-party module must meet the install criteria (release in the last 12 months, MIT, Apache-2.0, BSD or ISC, widely used, no cgo) because every application that installs the package compiles it.
- Document every exported identifier with a doc comment that starts with its name: these modules are libraries read on pkg.go.dev. Inside function bodies, comments only for a why the code can't show.
- Every claim in a README is backed by a test.

## Tests

Test through the package's public API the way an application uses it: HTTP requests through `laraveltest.Client` (`client.Get(...)`, `client.Post(...)`), console commands (`client.Command(...)`), and services from `client.Context()`. A test that needs different settings passes `laraveltest.Env(map[string]string{...})` to `newApp`.

## Releasing

A module is released by tagging `<dir>/v<version>`. `scripts/release.sh` does it at a commit of `origin/main`: for each module whose newest `CHANGELOG.md` version has no tag yet, it pushes the tag, creates a GitHub release with that section, and asks the Go proxy to fetch it so pkg.go.dev lists it. The `Release` workflow runs it after CI passes on `main`; while Actions can't run, the user runs it locally. `scripts/bump-version.sh <dir> <patch|minor|major|x.y.z>` turns `## Unreleased` into the new version. Never create release tags by hand or with plain `git tag`. The steps, in Spanish, are in `PUBLICAR.md`.
