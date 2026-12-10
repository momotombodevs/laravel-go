package chunkupload_test

import (
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

func TestNumberedClientsAssembleTheChunksInAnyOrder(t *testing.T) {
	orders := map[string][]int{"in order": {0, 1, 2}, "out of order": {2, 0, 1}}

	for _, c := range numberedClients {
		for name, order := range orders {
			t.Run(c.name+" "+name, func(t *testing.T) {
				client := newApp(t)
				content := sample(30)
				chunks := split(content, 10)

				c.send(client, "/uploads", "upload-1", chunks, order[0]).AssertOK().AssertExactJSON(progress(33))
				c.send(client, "/uploads", "upload-1", chunks, order[1]).AssertOK().AssertExactJSON(progress(66))
				res := c.send(client, "/uploads", "upload-1", chunks, order[2]).AssertOK()

				file := res.JSON[finished]()
				if file.Name != "notes.txt" || file.Size != 30 || file.MimeType != "text/plain" {
					t.Errorf("got %+v, want notes.txt, 30 bytes, text/plain", file)
				}
				client.Disk("local").AssertContents(file.Path, string(content))
			})
		}
	}
}

func TestContentRangeChunksAssembleInAnyOrder(t *testing.T) {
	tests := map[string][][2]int{
		"in order":     {{0, 9}, {10, 19}, {20, 29}},
		"out of order": {{20, 29}, {0, 9}, {10, 19}},
		"overlapping":  {{0, 14}, {10, 19}, {15, 29}},
	}

	for name, ranges := range tests {
		t.Run(name, func(t *testing.T) {
			client := newApp(t)
			content := sample(30)

			for _, r := range ranges[:2] {
				sendRange(client, content, r[0], r[1]).AssertOK()
			}
			file := sendRange(client, content, ranges[2][0], ranges[2][1]).AssertOK().JSON[finished]()

			client.Disk("local").AssertContents(file.Path, string(content))
		})
	}
}

func TestContentRangeProgressCountsBytes(t *testing.T) {
	client := newApp(t)
	content := sample(40)

	sendRange(client, content, 0, 9).AssertExactJSON(progress(25))
	sendRange(client, content, 30, 39).AssertExactJSON(progress(50))
}

func TestMalformedContentRangesAreRejected(t *testing.T) {
	tests := map[string]string{
		"not bytes":         "items 0-9/30",
		"end before start":  "bytes 9-0/30",
		"end past the size": "bytes 0-30/30",
		"unknown size":      "bytes 0-9/*",
		"wrong chunk size":  "bytes 0-19/30",
	}

	for name, header := range tests {
		t.Run(name, func(t *testing.T) {
			client := newApp(t)

			client.WithHeader("Content-Range", header).
				Upload("/uploads", nil, webtest.File{Field: "file", Name: "notes.txt", Content: sample(10)}).
				AssertBadRequest()
		})
	}
}

func TestMalformedChunkNumbersAreRejected(t *testing.T) {
	tests := map[string]url.Values{
		"chunk zero":           {"resumableChunkNumber": {"0"}, "resumableTotalChunks": {"3"}, "resumableIdentifier": {"a"}},
		"chunk past the total": {"resumableChunkNumber": {"4"}, "resumableTotalChunks": {"3"}, "resumableIdentifier": {"a"}},
		"no chunks":            {"resumableChunkNumber": {"1"}, "resumableTotalChunks": {"0"}, "resumableIdentifier": {"a"}},
		"not a number":         {"resumableChunkNumber": {"one"}, "resumableTotalChunks": {"3"}, "resumableIdentifier": {"a"}},
		"long identifier":      {"resumableChunkNumber": {"1"}, "resumableTotalChunks": {"3"}, "resumableIdentifier": {strings.Repeat("a", 256)}},
		"negative size":        {"resumableChunkNumber": {"1"}, "resumableTotalChunks": {"3"}, "resumableIdentifier": {"a"}, "resumableTotalSize": {"-1"}},
	}

	for name, fields := range tests {
		t.Run(name, func(t *testing.T) {
			client := newApp(t)

			client.Upload("/uploads", fields, webtest.File{Field: "file", Name: "notes.txt", Content: sample(10)}).
				AssertBadRequest()
		})
	}
}

func TestTestChunksAnswersWhetherAChunkIsStored(t *testing.T) {
	for _, c := range numberedClients[:3] {
		t.Run(c.name, func(t *testing.T) {
			client := newApp(t)
			chunks := split(sample(30), 10)
			query := "/uploads?" + c.fields("upload-1", 1, 3).Encode()

			client.Get(query).AssertNoContent()
			c.send(client, "/uploads", "upload-1", chunks, 1).AssertOK()
			client.Get(query).AssertOK().AssertExactJSON(progress(33))
		})
	}
}

func TestATestRequestMustDescribeAChunk(t *testing.T) {
	client := newApp(t)

	client.Get("/uploads").AssertBadRequest()
}

func TestARetriedLastChunkAssemblesTheFileOnce(t *testing.T) {
	client := newApp(t)
	content := sample(30)
	chunks := split(content, 10)

	resumable.send(client, "/uploads", "upload-1", chunks, 0).AssertOK()
	resumable.send(client, "/uploads", "upload-1", chunks, 1).AssertOK()
	file := resumable.send(client, "/uploads", "upload-1", chunks, 2).AssertOK().JSON[finished]()
	resumable.send(client, "/uploads", "upload-1", chunks, 2).AssertOK().AssertExactJSON(progress(33))

	client.Disk("local").AssertContents(file.Path, string(content))
	if assembled := assembledFiles(t, client); len(assembled) != 1 {
		t.Errorf("got assembled files %v, want one", assembled)
	}
}

func TestParallelChunksAssembleTheFileOnce(t *testing.T) {
	client := newApp(t)
	content := sample(200)
	chunks := split(content, 10)
	dropzone := numberedClients[3]
	client.Get("/uploads?" + resumable.fields("start-the-session", 0, 1).Encode()).AssertNoContent()

	responses := make([]*webtest.Response, len(chunks))
	var wg sync.WaitGroup
	for i := range chunks {
		wg.Go(func() {
			responses[i] = dropzone.send(client, "/uploads", "6f1c9a1e-uuid", chunks, i)
		})
	}
	wg.Wait()

	var files []finished
	for _, res := range responses {
		res.AssertOK()
		if file := res.JSON[finished](); file.Path != "" {
			files = append(files, file)
		}
	}
	if len(files) != 1 {
		t.Fatalf("got %d finished responses, want 1", len(files))
	}
	client.Disk("local").AssertContents(files[0].Path, string(content))
	if assembled := assembledFiles(t, client); len(assembled) != 1 {
		t.Errorf("got assembled files %v, want one", assembled)
	}
}

func TestAChunkOverTheRouteLimitIsRejected(t *testing.T) {
	client := newApp(t)
	chunks := split(sample(3*routeUploadLimit), routeUploadLimit+1)

	resumable.send(client, "/uploads", "upload-1", chunks, 0).AssertStatus(http.StatusRequestEntityTooLarge)
}

func TestAFileOverTheMaximumSizeIsRejected(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CHUNKUPLOAD_MAX_SIZE": "25"}))
	content := sample(30)
	chunks := split(content, 10)

	t.Run("declared size", func(_ *testing.T) {
		fields := resumable.fields("declared", 0, 3)
		fields.Set("resumableTotalSize", "30")
		client.Upload("/uploads", fields, webtest.File{Field: "file", Name: "notes.txt", Content: chunks[0]}).
			AssertStatus(http.StatusRequestEntityTooLarge)
	})

	t.Run("content range", func(_ *testing.T) {
		sendRange(client, content, 0, 9).AssertStatus(http.StatusRequestEntityTooLarge)
	})

	t.Run("chunks that add up past it", func(t *testing.T) {
		resumable.send(client, "/uploads", "undeclared", chunks, 0).AssertOK()
		resumable.send(client, "/uploads", "undeclared", chunks, 1).AssertOK()
		resumable.send(client, "/uploads", "undeclared", chunks, 2).AssertStatus(http.StatusRequestEntityTooLarge)
		if files := filesOnDisk(t, client, "local", ""); len(files) != 0 {
			t.Errorf("got %v after the 413, want the upload deleted", files)
		}

		resumable.send(client, "/uploads", "undeclared", chunks, 2).AssertOK().AssertExactJSON(progress(33))
		if files := filesOnDisk(t, client, "local", ""); len(files) != 1 {
			t.Errorf("got %v after a retry, want only the retried chunk", files)
		}
	})

	t.Run("whole file", func(_ *testing.T) {
		client.Upload("/uploads", nil, webtest.File{Field: "file", Name: "notes.txt", Content: content}).
			AssertStatus(http.StatusRequestEntityTooLarge)
	})
}

func TestAnUploadIsDeletedOnceItsChunksHoldMoreThanTheMaximumSize(t *testing.T) {
	maxSize := laraveltest.Env(map[string]string{"CHUNKUPLOAD_MAX_SIZE": "25"})

	t.Run("a made-up chunk total", func(t *testing.T) {
		client := newApp(t, maxSize)
		chunk := wholeFile(sample(20))

		client.Upload("/uploads", resumable.fields("bomb", 0, 1000000), chunk).AssertOK()
		client.Upload("/uploads", resumable.fields("bomb", 1, 1000000), chunk).AssertStatus(http.StatusRequestEntityTooLarge)

		if files := filesOnDisk(t, client, "local", ""); len(files) != 0 {
			t.Errorf("got %v, want the upload deleted", files)
		}
	})

	t.Run("overlapping ranges", func(t *testing.T) {
		client := newApp(t, maxSize)
		content := sample(25)

		for end := range 6 {
			sendRange(client, content, 0, end).AssertOK()
		}
		sendRange(client, content, 0, 6).AssertStatus(http.StatusRequestEntityTooLarge)

		if files := filesOnDisk(t, client, "local", ""); len(files) != 0 {
			t.Errorf("got %v, want the upload deleted", files)
		}
	})
}

func TestAResentChunkReplacesTheOneStoredBefore(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CHUNKUPLOAD_MAX_SIZE": "25"}))
	content := sample(25)
	chunks := split(content, 10)

	client.Upload("/uploads", resumable.fields("upload-1", 0, 3), wholeFile(sample(20))).AssertOK()
	resumable.send(client, "/uploads", "upload-1", chunks, 0).AssertOK()
	resumable.send(client, "/uploads", "upload-1", chunks, 1).AssertOK()
	file := resumable.send(client, "/uploads", "upload-1", chunks, 2).AssertOK().JSON[finished]()

	client.Disk("local").AssertContents(file.Path, string(content))
}

func TestAThrottledRouteLimitsHowFastAClientSendsChunks(t *testing.T) {
	client := newApp(t)
	chunk := wholeFile(sample(10))

	for i := range throttledChunks {
		client.Upload("/throttled", resumable.fields("upload-1", i, 10), chunk).AssertOK()
	}

	client.Upload("/throttled", resumable.fields("upload-1", throttledChunks, 10), chunk).AssertTooManyRequests()
}

func TestAnIdentifierCantNameAPath(t *testing.T) {
	client := newApp(t)
	content := sample(20)
	chunks := split(content, 10)

	resumable.send(client, "/uploads", "../../escaped", chunks, 0).AssertOK()

	chunkPath := regexp.MustCompile(`^chunkupload/[0-9a-f]{64}/0-0-10\.part$`)
	for _, disk := range []string{"local", "public"} {
		for _, file := range filesOnDisk(t, client, disk, "") {
			if !chunkPath.MatchString(file) {
				t.Errorf("the chunk went to %s on the %s disk, want chunkupload/<hash>/0-0-10.part", file, disk)
			}
		}
	}

	file := resumable.send(client, "/uploads", "../../escaped", chunks, 1).AssertOK().JSON[finished]()
	client.Disk("local").AssertContents(file.Path, string(content))
}

func TestAnotherSessionCantAddToOrFinishAnUpload(t *testing.T) {
	client := newApp(t)
	content := sample(30)
	chunks := split(content, 10)
	intruder := client.NewBrowser()

	resumable.send(client, "/uploads", "upload-1", chunks, 0).AssertOK()
	resumable.send(client, "/uploads", "upload-1", chunks, 1).AssertOK()
	intruder.Upload("/uploads", resumable.fields("upload-1", 2, 3), webtest.File{Field: "file", Name: "notes.txt", Content: []byte("intruder!!")}).
		AssertOK().
		AssertExactJSON(progress(33))
	intruder.Get("/uploads?" + resumable.fields("upload-1", 0, 3).Encode()).AssertNoContent()

	file := resumable.send(client, "/uploads", "upload-1", chunks, 2).AssertOK().JSON[finished]()
	client.Disk("local").AssertContents(file.Path, string(content))
}

func TestUploadsBelongToTheLoggedInUserAcrossSessions(t *testing.T) {
	client := newApp(t)
	content := sample(30)
	chunks := split(content, 10)
	taylor := &user{ID: "1"}
	laptop, phone := client.ActingAs(taylor), client.NewBrowser().ActingAs(taylor)
	other := client.NewBrowser().ActingAs(&user{ID: "2"})

	resumable.send(laptop, "/uploads", "upload-1", chunks, 0).AssertOK()
	resumable.send(phone, "/uploads", "upload-1", chunks, 1).AssertOK().AssertExactJSON(progress(66))
	resumable.send(other, "/uploads", "upload-1", chunks, 2).AssertOK().AssertExactJSON(progress(33))

	file := resumable.send(laptop, "/uploads", "upload-1", chunks, 2).AssertOK().JSON[finished]()
	client.Disk("local").AssertContents(file.Path, string(content))
}

func TestARouteWithoutASessionNeedsALoggedInUser(t *testing.T) {
	client := newApp(t)
	chunks := split(sample(20), 10)

	resumable.send(client, "/api/uploads", "upload-1", chunks, 0).AssertUnauthorized()
	resumable.send(client.ActingAs(&user{ID: "1"}), "/api/uploads", "upload-1", chunks, 0).AssertOK()
}

func TestAFileWithoutChunkFieldsIsFinishedAtOnce(t *testing.T) {
	client := newApp(t)
	content := sample(30)

	file := client.Upload("/uploads", nil, webtest.File{Field: "file", Name: "small.txt", Content: content}).
		AssertOK().
		JSON[finished]()

	if file.Name != "small.txt" || file.Size != 30 {
		t.Errorf("got %+v, want small.txt with 30 bytes", file)
	}
	client.Disk("local").AssertContents(file.Path, string(content))
}

func TestARequestWithoutTheFileIsRejected(t *testing.T) {
	client := newApp(t)

	client.Upload("/uploads", resumable.fields("upload-1", 0, 3)).AssertBadRequest()
}

func TestReceiveAcceptsOnlyTheClientsItIsGiven(t *testing.T) {
	client := newApp(t)
	chunks := split(sample(30), 10)
	dropzone := numberedClients[3]

	dropzone.send(client, "/dropzone", "uuid-1", chunks, 0).AssertOK().AssertExactJSON(progress(33))

	file := resumable.send(client, "/dropzone", "upload-1", chunks, 0).AssertOK().JSON[finished]()
	client.Disk("local").AssertContents(file.Path, string(chunks[0]))
}

type user struct{ ID string }

func (u user) AuthIdentifier() string    { return u.ID }
func (u user) AuthPassword() string      { return "" }
func (u user) AuthRememberToken() string { return "" }

func TestAFailedCleanupStillHandsOverTheFile(t *testing.T) {
	client := newApp(t)
	content := sample(20)
	chunks := split(content, 10)
	resumable.send(client, "/uploads", "upload-1", chunks, 0).AssertOK()
	root := config.From(client.Context()).Filesystems.Disks["local"].(config.LocalDisk).Root
	stuck := filepath.Join(root, filepath.Dir(filesOnDisk(t, client, "local", "chunkupload")[0]), "stuck")
	if err := os.Mkdir(stuck, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stuck, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	writable, err := os.Stat(stuck)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stuck, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stuck, writable.Mode()) })

	res := resumable.send(client, "/uploads", "upload-1", chunks, 1).AssertOK().AssertReported(fs.ErrPermission)

	client.Disk("local").AssertContents(res.JSON[finished]().Path, string(content))
}
