package zipstream_test

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/momotombodevs/laravel-go/zipstream"
)

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{laraveltest.FakeDisk("local")}, with...)

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{zipstream.New()},
	}, with...)
}

func serveDownload(build func(zip *zipstream.Zip) *zipstream.Zip) laraveltest.Option {
	return laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Routes.Web = func(route *routing.Router, _ *config.Config) {
			route.Get("/download", func(r *web.Request) *web.Response {
				return build(zipstream.From(r).Create("package.zip")).Response()
			})
		}
	})
}

func put(t testing.TB, client *laraveltest.Client, path, contents string) {
	t.Helper()

	if err := storage.Use("local").Put(client.Context(), path, []byte(contents)); err != nil {
		t.Fatal(err)
	}
}

func localFile(t testing.TB, name, contents string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

type unzipped struct {
	Name     string
	Contents string
	Method   uint16
	Modified time.Time
}

// Reading each file to the end is what makes archive/zip verify its CRC-32.
func unzip(t testing.TB, body string) []unzipped {
	t.Helper()

	archive, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("the body isn't a valid zip: %v", err)
	}

	files := []unzipped{}
	for _, file := range archive.File {
		opened, err := file.Open()
		if err != nil {
			t.Fatalf("opening %s: %v", file.Name, err)
		}
		contents, err := io.ReadAll(opened)
		err = errors.Join(err, opened.Close())
		if err != nil {
			t.Fatalf("reading %s: %v", file.Name, err)
		}
		files = append(files, unzipped{Name: file.Name, Contents: string(contents), Method: file.Method, Modified: file.Modified})
	}

	return files
}

func listing(files []unzipped) []string {
	all := make([]string, len(files))
	for i, file := range files {
		all[i] = file.Name + "=" + file.Contents
	}

	return all
}

func assertExactLength(t testing.TB, res *webtest.Response) {
	t.Helper()

	length := res.Header.Get("Content-Length")
	if length != strconv.Itoa(len(res.Body)) {
		t.Fatalf("Content-Length is %q, but the body has %d bytes", length, len(res.Body))
	}
}
