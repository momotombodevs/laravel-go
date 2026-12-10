package chunkupload

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/storage"
)

type clearCommand struct{}

func (*clearCommand) Name() string { return "chunkupload:clear" }

func (*clearCommand) Description() string {
	return "Delete chunked uploads that received nothing for CHUNKUPLOAD_CLEAR_AFTER"
}

func (*clearCommand) Run(ctx context.Context, c *console.Console) error {
	deleted, err := From(ctx).clear(ctx)
	if err != nil {
		return err
	}
	c.Successf("Deleted %d stale uploads.", deleted)

	return nil
}

// clear judges an unfinished upload by its newest chunk, so an upload that
// takes longer than ClearAfter keeps its early chunks while new ones arrive.
func (c *ChunkUpload) clear(ctx context.Context) (int, error) {
	disk := c.disk()
	cutoff := date.Now(ctx).Add(-c.cfg.ClearAfter)
	deleted := 0

	for file, err := range disk.Files(ctx, root) {
		if err != nil {
			return deleted, fmt.Errorf("chunkupload: list files: %w", err)
		}
		stale, err := modifiedBefore(ctx, disk, file, cutoff)
		if err != nil {
			return deleted, err
		}
		if !stale {
			continue
		}
		if err := disk.Delete(ctx, file); err != nil {
			return deleted, fmt.Errorf("chunkupload: delete %s: %w", file, err)
		}
		deleted++
	}

	for dir, err := range disk.Directories(ctx, root) {
		if err != nil {
			return deleted, fmt.Errorf("chunkupload: list uploads: %w", err)
		}
		stale, err := staleUpload(ctx, disk, dir, cutoff)
		if err != nil {
			return deleted, err
		}
		if !stale {
			continue
		}
		if err := disk.DeleteDirectory(ctx, dir); err != nil {
			return deleted, fmt.Errorf("chunkupload: delete %s: %w", dir, err)
		}
		deleted++
	}

	return deleted, nil
}

// staleUpload leaves an empty directory alone, because a chunk's first write
// creates its directory before the chunk is in it.
func staleUpload(ctx context.Context, disk *storage.Disk, dir string, cutoff time.Time) (bool, error) {
	found := false
	for file, err := range disk.Files(ctx, dir) {
		if err != nil {
			return false, fmt.Errorf("chunkupload: list chunks: %w", err)
		}
		stale, err := modifiedBefore(ctx, disk, file, cutoff)
		if err != nil {
			return false, err
		}
		if !stale {
			return false, nil
		}
		found = true
	}

	return found, nil
}

func modifiedBefore(ctx context.Context, disk *storage.Disk, file string, cutoff time.Time) (bool, error) {
	modified, err := disk.LastModified(ctx, file)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("chunkupload: stat %s: %w", file, err)
	}

	return modified.Before(cutoff), nil
}
