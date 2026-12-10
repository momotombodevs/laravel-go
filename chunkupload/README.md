# Chunk Upload for Laravel Go

Receive large files that the browser uploads in chunks, in a [Laravel Go](https://laravel.com/go) application. The package stores each chunk on a storage disk, and once the last one arrives it assembles them into one file and hands it to your handler, which moves it wherever it belongs. It speaks the protocols of Resumable.js, Flow.js, simple-uploader.js, Dropzone with `chunking: true`, and any client that sends each chunk with a `Content-Range` header, like blueimp jQuery-File-Upload. Chunks may arrive in any order and in parallel, and each file is assembled exactly once.

A Go port of [`pion/laravel-chunk-upload`](https://github.com/pionl/laravel-chunk-upload). Community package, not affiliated with Laravel.

## Installation

```shell
go get github.com/momotombodevs/laravel-go/chunkupload
```

Then add the package to `Packages` in `bootstrap/app.go`:

```go
package bootstrap

import (
	"github.com/momotombodevs/laravel-go/chunkupload"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{chunkupload.New()},
		// ...
	}
}
```

## Configuration

| Variable | Default | What it does |
| --- | --- | --- |
| `CHUNKUPLOAD_DISK` | `local` | The [storage disk](https://laravel.com/go/docs/filesystem) that keeps chunks and assembled files, under `chunkupload/`. |
| `CHUNKUPLOAD_MAX_SIZE` | `1073741824` (1 GiB) | The largest file, in bytes, that an upload's chunks may add up to. A chunk that would take an upload past it gets a `413`, and the upload is deleted. |
| `CHUNKUPLOAD_CLEAR_AFTER` | `24h` | How long an unfinished upload may go without a new chunk before `chunkupload:clear` deletes it, as a Go duration. |
| `CHUNKUPLOAD_SCHEDULE` | `true` | Runs `chunkupload:clear` every hour when the application runs its scheduler. |

A disk that doesn't exist, or a size or duration that doesn't parse, stops the application from starting with an error that names the variable. To set a value in code instead, pass a function to `New`:

```go
chunkupload.New(func(cfg *chunkupload.Config) {
	cfg.MaxSize = 4 << 30
})
```

## Usage

### Receiving chunks

Point the upload library at one route for `GET` and `POST`, and call `chunkupload.Receive` with the name of the file field. Until the last chunk arrives, `Receive` returns a result without a file, and `Response` answers the library with the progress it expects, `{"done": 66, "status": true}`. With the last chunk, `File` holds the assembled file:

```go
package uploads

import (
	"github.com/momotombodevs/laravel-go/chunkupload"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

func Store(r *web.Request) *web.Response {
	upload, err := chunkupload.Receive(r, "file")
	if err != nil {
		return web.Fail(err)
	}
	if upload.File == nil {
		return upload.Response()
	}

	path, err := upload.File.Store(r, storage.Use("public"), "videos")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{
		"path":      path,
		"name":      upload.File.Name,
		"mime_type": upload.File.ContentType,
	})
}
```

```go
route.Get("/uploads", uploads.Store)
route.Post("/uploads", uploads.Store)
```

The `GET` route answers the `testChunks` requests of Resumable.js, Flow.js, and simple-uploader.js: `200` for a chunk the server already has, so the library skips it, and `204` for one it doesn't.

The assembled `File` has its `Disk` and `Path`, the `Name` the client sent, its `Size`, and a `ContentType` detected from its bytes, as `web.Upload.ContentType` does. `Store` moves it to a directory on a disk under a random name with the extension its bytes call for, and `StoreAs` moves it to a name you choose. Never use `Name` as a path. If your handler doesn't move the file, `chunkupload:clear` deletes it after `CHUNKUPLOAD_CLEAR_AFTER`.

`Receive` detects the library from the request. A request without chunk fields, like a Dropzone file smaller than its `chunkSize` or a blueimp file below `maxChunkSize`, is a whole file, and `Receive` returns it at once. To accept only some libraries, name them; requests from the others are then whole files too:

```go
upload, err := chunkupload.Receive(r, "file", chunkupload.Dropzone)
```

When chunks arrive in parallel, or the library retries the last chunk, only one request receives the `File`, and the others get progress. A cache lock decides which, so when several servers handle uploads, use a cache store they share, like `database` or `redis`.

### Who an upload belongs to

An upload belongs to the logged-in user, or to the session for a guest, so nobody else can add chunks to it or finish it, even with the same identifier. The library's identifier is hashed into the directory name, so it can't name a path. A guest's page must come from your application, so the browser has the session cookie. On a route without a session, like one in `routes/api.go`, `Receive` answers `401` unless a user is logged in.

Routes in the `web` group check CSRF. Send the token from the [`<meta>` tag](https://laravel.com/go/docs/csrf) in an `X-CSRF-TOKEN` header, as the examples below do.

### Request limits

Each chunk is one request, so the route's [request limit](https://laravel.com/go/docs/routing#request-limits) caps a chunk's size: by default, a multipart request may be up to 16 MiB. For larger chunks, raise `Uploads` on the route. A chunk over the limit gets a `413` before your handler runs. The request that brings the last chunk also assembles the file, so for files that take longer than the route's 30 seconds to copy, raise its `Timeout` too:

```go
route.Post("/uploads", uploads.Store).
	Limits(web.Limits{Uploads: 64 << 20}).
	Timeout(5 * time.Minute).
	Middleware(middleware.ThrottlePerMinute(120).WithBucket("chunkupload"))
```

`CHUNKUPLOAD_MAX_SIZE` caps what one upload stores, but not how many uploads a client starts, so [throttle](https://laravel.com/go/docs/rate-limiting) the route as above: a client that sends chunks faster gets a `429`. Give it a bucket of its own, because a file of many chunks uses up a limit that other routes share. Pick the limit from your chunk size: at 120 chunks a minute of 64 MiB, a client may send about 128 MiB a second.

`Receive` fails with a `*web.Error` that `web.Fail` renders: `400` for a malformed chunk (a chunk number past the total, a `Content-Range` that doesn't match the chunk's size, or no file in the field), `401` for a request with neither a user nor a session, and `413` for a file larger than `CHUNKUPLOAD_MAX_SIZE`. After a `413`, the upload's chunks are gone, so retrying a chunk starts the upload over.

### Clearing stale uploads

`chunkupload:clear` deletes the unfinished uploads whose newest chunk is older than `CHUNKUPLOAD_CLEAR_AFTER`, so an upload that is still receiving chunks keeps its early ones, and the assembled files that no handler moved. The package schedules it every hour:

```shell
laravel chunkupload:clear
```

### Dropzone in a view

```html
<meta name="csrf-token" content="{{csrfToken}}">

<form action="/uploads" class="dropzone" id="video-upload"></form>

<script>
	Dropzone.options.videoUpload = {
		paramName: "file",
		chunking: true,
		chunkSize: 2 * 1024 * 1024,
		retryChunks: true,
		headers: {"X-CSRF-TOKEN": document.querySelector('meta[name="csrf-token"]').content},
		init() {
			this.on("success", (file, response) => console.log(response.path));
		},
	};
</script>
```

### Resumable.js in an Inertia page

```tsx
import Resumable from 'resumablejs';
import { useEffect, useRef, useState } from 'react';

export default function UploadVideo() {
    const browse = useRef<HTMLButtonElement>(null);
    const [done, setDone] = useState(0);
    const [path, setPath] = useState<string>();

    useEffect(() => {
        const uploader = new Resumable({
            target: '/uploads',
            fileParameterName: 'file',
            chunkSize: 4 * 1024 * 1024,
            simultaneousUploads: 1,
            headers: {
                'X-CSRF-TOKEN': document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')!.content,
            },
        });
        uploader.assignBrowse(browse.current!, false);
        uploader.on('fileAdded', () => uploader.upload());
        uploader.on('progress', () => setDone(Math.floor(uploader.progress() * 100)));
        uploader.on('fileSuccess', (_file, message) => setPath(JSON.parse(message).path));
    }, []);

    return (
        <div>
            <button ref={browse} type="button">Choose a video</button>
            <progress max={100} value={done} />
            {path && <p>Saved as {path}</p>}
        </div>
    );
}
```

The browser receives your handler's response for the file on the last chunk's request. With chunks in parallel (`simultaneousUploads` above 1, or Dropzone's `parallelChunkUploads`), the library may report another chunk's progress response as the last one, so upload one chunk at a time when the page needs that response.

## Differences from the PHP package

- One call, `chunkupload.Receive`, takes the place of `FileReceiver`, `HandlerFactory`, `receive()`, and `isFinished()`, and the assembled file is moved with `File.Store` or `File.StoreAs`.
- Chunks and assembled files live on any storage disk, S3 included. Chunks may arrive in any order and in parallel for every library, including `Content-Range` clients, where the PHP package needs the last chunk to arrive last.
- Uploads belong to the logged-in user or the session, and the library's identifier is hashed. There is no option to key uploads to the browser's IP address and user agent.
- `CHUNKUPLOAD_MAX_SIZE` caps the chunks an upload stores and the assembled file, which the PHP package doesn't.
- The clear command is `chunkupload:clear`, runs hourly, and keeps an upload for 24 hours after its newest chunk, where `uploads:clear` deletes each chunk 3 hours after it was written. There is no cron setting: turn off `CHUNKUPLOAD_SCHEDULE` and schedule the command yourself.
- Plupload and ng-file-upload, and registering handlers of your own, aren't ported.
