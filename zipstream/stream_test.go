package zipstream_test

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/momotombodevs/laravel-go/zipstream"
)

type recordedWrites struct {
	header http.Header
	status int
	sizes  []int
}

func (w *recordedWrites) Header() http.Header { return w.header }

func (w *recordedWrites) WriteHeader(status int) { w.status = status }

func (w *recordedWrites) Write(p []byte) (int, error) {
	w.sizes = append(w.sizes, len(p))

	return len(p), nil
}

func (w *recordedWrites) Flush() {}

func TestTheZipIsSentInPiecesWhileItIsBuilt(t *testing.T) {
	random := make([]byte, 6<<20)
	rand.Read(random)
	file := filepath.Join(t.TempDir(), "random.bin")
	if err := os.WriteFile(file, random, 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{zipstream.New()},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/download", func(r *web.Request) *web.Response {
				return zipstream.From(r).Create("random.zip").Add(file, "").Response()
			})
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})

	w := &recordedWrites{header: http.Header{}}
	app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/download", nil))

	total := 0
	for _, size := range w.sizes {
		total += size
	}
	if w.status != http.StatusOK || strconv.Itoa(total) != w.header.Get("Content-Length") {
		t.Fatalf("got status %d and %d bytes, with Content-Length %q", w.status, total, w.header.Get("Content-Length"))
	}
	if largest := slices.Max(w.sizes); largest > 1<<20 {
		t.Fatalf("a %d-byte zip arrived in %d writes, the largest of %d bytes", total, len(w.sizes), largest)
	}
}
