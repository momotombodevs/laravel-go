package chunkupload_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
)

func TestClearDeletesUploadsThatReceivedNoChunkForADay(t *testing.T) {
	client := newApp(t)
	chunks := split(sample(30), 10)
	resumable.send(client, "/uploads", "stalled", chunks, 0).AssertOK()

	client.Travel(23 * time.Hour).Command("chunkupload:clear").
		AssertSuccessful().
		AssertErrorOutputContains("Deleted 0 stale uploads.")
	if files := filesOnDisk(t, client, "local", "chunkupload"); len(files) != 1 {
		t.Fatalf("got %v after 23 hours, want the chunk kept", files)
	}

	client.Travel(2 * time.Hour).Command("chunkupload:clear").
		AssertSuccessful().
		AssertErrorOutputContains("Deleted 1 stale uploads.")
	if files := filesOnDisk(t, client, "local", "chunkupload"); len(files) != 0 {
		t.Errorf("got %v after 25 hours, want no files", files)
	}
}

func TestClearDeletesAssembledFilesThatNobodyStored(t *testing.T) {
	client := newApp(t)
	file := client.Upload("/uploads", nil, wholeFile(sample(30))).AssertOK().JSON[finished]()

	client.Travel(25 * time.Hour).Command("chunkupload:clear").AssertSuccessful()

	client.Disk("local").AssertMissing(file.Path)
}

func TestClearKeepsAnUploadWhoseNewestChunkIsRecent(t *testing.T) {
	client := newApp(t)
	chunks := split(sample(30), 10)
	resumable.send(client, "/uploads", "slow", chunks, 0).AssertOK()
	old := client.Now().Add(-30 * time.Hour)
	root := config.From(client.Context()).Filesystems.Disks["local"].(config.LocalDisk).Root
	for _, file := range filesOnDisk(t, client, "local", "chunkupload") {
		if err := os.Chtimes(filepath.Join(root, file), old, old); err != nil {
			t.Fatal(err)
		}
	}
	resumable.send(client, "/uploads", "slow", chunks, 1).AssertOK()

	client.Command("chunkupload:clear").AssertSuccessful().AssertErrorOutputContains("Deleted 0 stale uploads.")

	if files := filesOnDisk(t, client, "local", "chunkupload"); len(files) != 2 {
		t.Errorf("got %v, want both chunks kept", files)
	}
}

func TestClearAfterSetsHowLongUploadsAreKept(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CHUNKUPLOAD_CLEAR_AFTER": "1h"}))
	resumable.send(client, "/uploads", "stalled", split(sample(30), 10), 0).AssertOK()

	client.Travel(2 * time.Hour).Command("chunkupload:clear").
		AssertSuccessful().
		AssertErrorOutputContains("Deleted 1 stale uploads.")
}

func TestClearIsScheduledHourly(t *testing.T) {
	client := newApp(t)

	client.Command("schedule:list").AssertSuccessful().AssertOutputContains("chunkupload:clear  0 * * * *")
}

func TestTheScheduleCanBeTurnedOff(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CHUNKUPLOAD_SCHEDULE": "false"}))

	client.Command("schedule:list").AssertOutputMissing("chunkupload:clear")
}
