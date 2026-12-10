# Zipstream for Laravel Go

Build a zip on the fly and stream it to the browser as a download. Add files from local paths, from any storage disk (local, S3, or Laravel Cloud), and from raw content, and return the zip from a handler. Each file is copied into the response as it is read, so no temporary file is written and the archive is never held in memory. The browser starts saving right away, and with the default settings it knows the final size from the start. The same zip can be saved to a disk instead.

A Go port of [`stechstudio/laravel-zipstream`](https://github.com/stechstudio/laravel-zipstream). Community package, not affiliated with Laravel.

## Installation

```shell
go get github.com/momotombodevs/laravel-go/zipstream
```

Then add the package to `Packages` in `bootstrap/app.go`:

```go
import "github.com/momotombodevs/laravel-go/zipstream"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{zipstream.New()},
		// ...
	}
}
```

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `ZIPSTREAM_COMPRESSION_METHOD` | `store` | `store` copies files as they are: fast, light on the CPU, and the download announces its size. `deflate` makes the zip smaller. |
| `ZIPSTREAM_PREDICT_SIZE` | `true` | Send a `Content-Length` header with stored zips under 4 GiB, so browsers show the download's progress. |
| `ZIPSTREAM_CONFLICT_STRATEGY` | `skip` | What happens to a file whose path in the zip another file already has: `skip` keeps the first, `replace` keeps the last, and `rename` turns the later `file.txt` into `file_1.txt`. |
| `ZIPSTREAM_CASE_INSENSITIVE_CONFLICTS` | `true` | Treat `FILE.txt` and `file.TXT` as the same path, as Windows and macOS do when they extract the zip. |

An unknown method or strategy stops the application at startup, naming the variable to fix. To change a setting in code, pass a function to `New`:

```go
zipstream.New(func(cfg *zipstream.Config) {
	cfg.Method = zip.Deflate // archive/zip
	cfg.Conflict = zipstream.Rename
})
```

## Usage

Start a zip with `zipstream.From(r).Create`, add files, and return `Response`:

```go
package albums

import (
	"github.com/momotombodevs/laravel-go/zipstream"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

func Download(r *web.Request) *web.Response {
	// Verify that the user may download this album...

	album := r.PathValue("album")

	return zipstream.From(r).Create("album.zip").
		AddDirectoryFromDisk(storage.Use("s3"), "albums/"+album+"/photos", "photos").
		AddFromDisk(storage.Use("s3"), "albums/"+album+"/cover.jpg", "").
		Add("resources/licenses/photos.txt", "LICENSE.txt").
		AddRaw("Downloaded from Example", "README.txt").
		Response()
}
```

The response is an `application/zip` download saved under the name you pass to `Create`. Each file goes in the zip under the name you pass, or under its own file name when you pass `""`. A name may hold folders, like `"logs/today.txt"`:

- `Add(path, name)` adds a local file. A relative path resolves against your application's base path. Never build `path` from request input; use a disk for files a request names.
- `AddFromDisk(disk, path, name)` adds a file from a [storage disk](https://laravel.com/go/docs/filesystem).
- `AddDirectoryFromDisk(disk, directory, folder)` adds every file in a disk directory and its subdirectories, keeping their paths below `directory`, inside `folder` in the zip (or at its root when `folder` is `""`). A directory with no files adds nothing.
- `AddRaw(content, name)` adds a string as a file.

Before it sends anything, `Response` checks that every file exists and reads its size. A missing file becomes a `500` error response, reported like any other error, instead of a broken download. Files keep their last-modified time, and raw content gets the current time.

### Download size

With the default `store` method, the response carries the zip's exact `Content-Length`, as long as the zip is under 4 GiB. A `HEAD` request answers with that length without building the zip. With `deflate`, the size isn't known until the zip is built, so the download has no `Content-Length`.

### Names inside the zip

Names can't climb out of the folder the zip is extracted into: `../../.bashrc` becomes `.bashrc`, `/etc/passwd` becomes `etc/passwd`, and backslashes become slashes. A name that is empty, isn't valid UTF-8, or holds control characters turns the response into an error. Two files with the same path follow `ZIPSTREAM_CONFLICT_STRATEGY`.

### Saving to a disk

`SaveToDisk` writes the same zip to a path on a disk, replacing any file there, for example from a [queued job](https://laravel.com/go/docs/queues). It checks every file before it writes anything, so a missing file leaves no zip behind:

```go
err := zipstream.From(ctx).Create("orders.zip").
	AddDirectoryFromDisk(storage.Use("local"), "exports/orders", "").
	SaveToDisk(ctx, storage.Use("s3"), "archives/orders-2026.zip")
```

### Linking to the download

Link to the route with a plain anchor. Inertia's `<Link>` loads pages with XHR, which can't save a file:

```tsx
<a href={`/albums/${album.id}/download`}>Download album</a>
```

In an `html/template` view:

```html
<a href="{{route "albums.download" "album" .ID}}">Download album</a>
```

## Differences from the PHP package

- No `http://` or `s3://` sources: add S3, Laravel Cloud, and other remote files through a storage disk with `AddFromDisk`.
- No `cache` or `cacheToDisk` (stream and save at once), no `ZipStreaming` and `ZipStreamed` events, no custom file types, and no `setFilesize`: each file's size comes from the disk.
- No `ZIPSTREAM_ASCII_FILENAMES`: names stay UTF-8 and the zip marks them as UTF-8.
- `SaveToDisk` takes the zip's full path rather than a folder, and there's no `saveTo` for local paths: build a local disk with `storage.Build`.
- `Create` takes only the name; add files with the methods above.
- Names that climb with `..` or start with `/` are cleaned instead of written as given.
- `Content-Length` is sent only for zips under 4 GiB.
