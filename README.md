# Laravel Go packages by Momotombo Devs

Packages for [Laravel Go](https://laravel.com/go). Each package is its own Go module in a folder of this repository, so you install only the ones you need.

> [!NOTE]
> These packages are maintained by the community. They are not affiliated with, or endorsed by, Laravel.

| Package | What it does |
| --- | --- |
| [`clockwork`](clockwork) | See each request's status, duration, headers, database queries and log entries in the Clockwork browser extension for Chrome and Firefox. Off unless `APP_DEBUG` is on, and refuses to start in production. A port of `itsgoingd/clockwork` |
| [`html`](html) | A fluent, escaped builder for HTML elements and forms in `html/template` views: forms add the CSRF token and `_method`, and fields fill from old input, a bound model, or a default, and mark validation errors. A port of `spatie/laravel-html` |
| [`chunkupload`](chunkupload) | Receive large files that Resumable.js, Flow.js, simple-uploader.js, Dropzone or any `Content-Range` client uploads in chunks, assembled exactly once and scoped to the user or session, with an hourly cleanup of abandoned chunks. A port of `pion/laravel-chunk-upload` |
| [`cssinliner`](cssinliner) | Move the CSS of every outgoing email into `style` attributes, so Gmail and Outlook show it as designed, through a mailer that wraps the one that delivers it. A port of `fedeisas/laravel-mail-css-inliner` |
| [`zipstream`](zipstream) | Build a zip from local files, storage disks and raw content, and stream it as a download without a temporary file, or save it to a disk. A port of `stechstudio/laravel-zipstream` |
| [`pdfmerger`](pdfmerger) | Merge PDF files, whole documents or selected pages, from paths, bytes or storage disks, saved to a file or a disk, downloaded, or shown in the browser. A port of `webklex/laravel-pdfmerger` |

## Compatibility

| Packages | Laravel Go | Go |
| --- | --- | --- |
| 0.1 | 0.3 | 1.27 or later |

Laravel Go is in beta, and a new minor version may change its API.

## Installing a package

Every package is a normal Go module. Add it, then list it in `Packages` in `bootstrap/app.go`:

```shell
go get github.com/momotombodevs/laravel-go/zipstream
```

```go
import "github.com/momotombodevs/laravel-go/zipstream"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{zipstream.New()},
		// ...
	}
}
```

Each package's README explains its settings and API.

## Development

```shell
make check                    # every module: tidy, golangci-lint, go test -race, govulncheck
make check MODULE=zipstream   # one module
make check-fast               # go vet and go test
make fmt
```

The tools (golangci-lint, govulncheck) are Go tools in [`tools/go.mod`](tools/go.mod), so Go is the only thing to install. A new package goes in its own folder and follows [AGENTS.md](AGENTS.md).

## Releasing

A version of a package is a `<folder>/v<version>` tag. Merging a version bump into `main` releases it: once CI passes, the release workflow tags every package whose newest `CHANGELOG.md` version has no tag yet, creates its GitHub release, and asks the Go proxy to fetch it so pkg.go.dev lists it. `scripts/bump-version.sh <folder> <patch|minor|major|X.Y.Z>` prepares a version. The full guide, in Spanish, is [PUBLICAR.md](PUBLICAR.md).

## License

The MIT License (MIT). See [LICENSE.md](LICENSE.md) for more information.
