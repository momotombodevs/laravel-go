package chunkupload_test

import (
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"github.com/momotombodevs/laravel-go/chunkupload"
)

func TestTheDiskSettingChoosesWhereChunksGo(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CHUNKUPLOAD_DISK": "public"}))
	content := sample(20)
	chunks := split(content, 10)

	resumable.send(client, "/uploads", "upload-1", chunks, 0).AssertOK()
	if files := filesOnDisk(t, client, "public", "chunkupload"); len(files) != 1 {
		t.Errorf("got %v on the public disk, want the chunk", files)
	}
	if files := filesOnDisk(t, client, "local", ""); len(files) != 0 {
		t.Errorf("got %v on the local disk, want nothing", files)
	}

	file := resumable.send(client, "/uploads", "upload-1", chunks, 1).AssertOK().JSON[finished]()
	client.Disk("public").AssertContents(file.Path, string(content))
}

func TestABadSettingStopsTheApplication(t *testing.T) {
	tests := map[string]string{
		"CHUNKUPLOAD_DISK":        "nowhere",
		"CHUNKUPLOAD_MAX_SIZE":    "lots",
		"CHUNKUPLOAD_CLEAR_AFTER": "a while",
	}

	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(map[string]string{name: value}),
				Packages: []laravel.Package{chunkupload.New()},
			})

			if err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("got %v, want an error that names %s", err, name)
			}
		})
	}
}

func TestTheMaximumSizeIsOneGibibyteByDefault(t *testing.T) {
	client := newApp(t)

	for size, status := range map[string]int{"1073741824": 200, "1073741825": 413} {
		fields := resumable.fields(size, 0, 2)
		fields.Set("resumableTotalSize", size)
		client.Upload("/uploads", fields, wholeFile(sample(10))).AssertStatus(status)
	}
}

func TestConfigureChangesTheSettings(t *testing.T) {
	client := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Packages = []laravel.Package{chunkupload.New(func(cfg *chunkupload.Config) {
			cfg.MaxSize = 25
		})}
	}))

	client.Upload("/uploads", nil, wholeFile(sample(30))).AssertStatus(413)
}

func TestStoreMovesTheFileUnderARandomNameWithItsExtension(t *testing.T) {
	client := newApp(t)
	image := webtest.FakeImage("file", "holiday.png", 64, 64)
	chunks := split(image.Content, len(image.Content)/3+1)

	for i := range 2 {
		resumable.send(client, "/videos", "holiday", chunks, i).AssertOK()
	}
	file := resumable.send(client, "/videos", "holiday", chunks, 2).AssertOK().JSON[finished]()

	if !strings.HasPrefix(file.Path, "videos/") || !strings.HasSuffix(file.Path, ".png") || file.MimeType != "image/png" {
		t.Errorf("got %+v, want a .png in videos/ with type image/png", file)
	}
	client.Disk("public").AssertContents(file.Path, string(image.Content))
	if files := filesOnDisk(t, client, "local", ""); len(files) != 0 {
		t.Errorf("got %v left on the chunk disk, want nothing", files)
	}
}

func TestStoreAsMovesTheFileToTheNameGiven(t *testing.T) {
	client := newApp(t)
	content := sample(30)
	uploaded := client.Upload("/uploads", nil, wholeFile(content)).AssertOK().JSON[finished]()
	file := &chunkupload.File{Disk: storage.Use("local"), Path: uploaded.Path}

	path, err := file.StoreAs(client.Context(), storage.Use("public"), "notes", "mine.txt")
	if err != nil {
		t.Fatal(err)
	}

	if path != "notes/mine.txt" {
		t.Errorf("got %s, want notes/mine.txt", path)
	}
	client.Disk("public").AssertContents(path, string(content))
	client.Disk("local").AssertMissing(uploaded.Path)
}
