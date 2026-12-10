package chunkupload_test

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/momotombodevs/laravel-go/chunkupload"
)

const (
	routeUploadLimit = 64 << 10
	throttledChunks  = 3
)

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{laraveltest.FakeDisk("local", "public")}, with...)

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{chunkupload.New()},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/uploads", receive)
				route.Post("/uploads", receive).Limits(web.Limits{Uploads: routeUploadLimit})
				route.Post("/dropzone", func(r *web.Request) *web.Response {
					return respond(chunkupload.Receive(r, "file", chunkupload.Dropzone))
				})
				route.Post("/videos", storeVideo)
				route.Post("/throttled", receive).Middleware(middleware.ThrottlePerMinute(throttledChunks).WithBucket("chunkupload"))
			},
			API: func(route *routing.Router, _ *config.Config) {
				route.Post("/uploads", receive)
			},
		},
	}, with...)
}

type finished struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type"`
}

func receive(r *web.Request) *web.Response {
	return respond(chunkupload.Receive(r, "file"))
}

func respond(upload chunkupload.Result, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	if upload.File == nil {
		return upload.Response()
	}

	return web.JSON(finished{
		Path:     upload.File.Path,
		Name:     upload.File.Name,
		Size:     upload.File.Size,
		MimeType: upload.File.ContentType,
	})
}

func storeVideo(r *web.Request) *web.Response {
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

	return web.JSON(finished{Path: path, Name: upload.File.Name, Size: upload.File.Size, MimeType: upload.File.ContentType})
}

type numbered struct {
	name                      string
	number, total, identifier string
	first                     int
}

var resumable = numbered{"Resumable.js", "resumableChunkNumber", "resumableTotalChunks", "resumableIdentifier", 1}

var numberedClients = []numbered{
	resumable,
	{"Flow.js", "flowChunkNumber", "flowTotalChunks", "flowIdentifier", 1},
	{"simple-uploader.js", "chunkNumber", "totalChunks", "identifier", 1},
	{"Dropzone", "dzchunkindex", "dztotalchunkcount", "dzuuid", 0},
}

func (n numbered) fields(identifier string, index, total int) url.Values {
	return url.Values{
		n.number:     {strconv.Itoa(index + n.first)},
		n.total:      {strconv.Itoa(total)},
		n.identifier: {identifier},
	}
}

func (n numbered) send(client *laraveltest.Client, path, identifier string, chunks [][]byte, index int) *webtest.Response {
	return client.Upload(path, n.fields(identifier, index, len(chunks)), webtest.File{
		Field:   "file",
		Name:    "notes.txt",
		Content: chunks[index],
	})
}

func sendRange(client *laraveltest.Client, content []byte, start, end int) *webtest.Response {
	return client.
		WithHeader("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(content))).
		Upload("/uploads", nil, webtest.File{Field: "file", Name: "notes.txt", Content: content[start : end+1]})
}

func split(content []byte, size int) [][]byte {
	return slices.Collect(slices.Chunk(content, size))
}

func sample(size int) []byte {
	content := make([]byte, size)
	for i := range content {
		content[i] = "abcdefghijklmnopqrstuvwxyz0123456789"[i%36]
	}

	return content
}

func progress(done int) map[string]any {
	return map[string]any{"done": done, "status": true}
}

func filesOnDisk(t *testing.T, client *laraveltest.Client, disk, directory string) []string {
	t.Helper()

	var files []string
	for file, err := range storage.Use(disk).AllFiles(client.Context(), directory) {
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}

	return files
}

func assembledFiles(t *testing.T, client *laraveltest.Client) []string {
	t.Helper()

	var files []string
	for file, err := range storage.Use("local").Files(client.Context(), "chunkupload") {
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}

	return files
}

func wholeFile(content []byte) webtest.File {
	return webtest.File{Field: "file", Name: "notes.txt", Content: content}
}
