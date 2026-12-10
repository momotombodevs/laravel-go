package zipstream

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

// Zip is a zip archive that is built while it is sent. Add files to it, then
// return [Zip.Response] from a handler or call [Zip.SaveToDisk]. Nothing is
// read until then.
type Zip struct {
	name    string
	cfg     Config
	sources []source
}

// Add adds the local file at path, stored in the zip as name, or under the
// file's own name when name is "". A name may hold folders, like
// "logs/today.txt". A relative path resolves against the application's base
// path. Never build path from request input: use [Zip.AddFromDisk] for files
// that a request names.
func (z *Zip) Add(path, name string) *Zip {
	z.sources = append(z.sources, localFile(path, name))

	return z
}

// AddFromDisk adds the file at path on disk, stored in the zip as name, or
// under the file's own name when name is "".
func (z *Zip) AddFromDisk(disk *storage.Disk, path, name string) *Zip {
	z.sources = append(z.sources, diskFile(disk, path, name))

	return z
}

// AddDirectoryFromDisk adds every file in directory on disk and its
// subdirectories, keeping their paths below directory, inside folder in the
// zip, or at the zip's root when folder is "".
func (z *Zip) AddDirectoryFromDisk(disk *storage.Disk, directory, folder string) *Zip {
	z.sources = append(z.sources, diskDirectory(disk, directory, folder))

	return z
}

// AddRaw adds content as a file named name.
func (z *Zip) AddRaw(content, name string) *Zip {
	z.sources = append(z.sources, raw(content, name))

	return z
}

// Response returns a download of the zip, which the browser starts saving
// while the zip is still being built. Before it sends anything, it checks
// that every file exists and reads its size, so a missing file becomes an
// error response instead of a broken download. With zip.Store and
// Config.PredictSize, a zip under 4 GiB announces its exact Content-Length.
func (z *Zip) Response() *web.Response {
	var (
		request *web.Request
		entries []entry
	)

	return web.StreamDownload(z.name, func(w io.Writer) error {
		return z.write(request, w, entries)
	}).WithHeader("Content-Type", "application/zip").Then(func(r *web.Request, res *web.Response) error {
		resolved, err := z.resolve(r)
		if err != nil {
			return err
		}
		request, entries = r, resolved
		if z.cfg.Method != zip.Store || !z.cfg.PredictSize {
			return nil
		}
		if size, ok := predictSize(entries); ok {
			res.Header.Set("Content-Length", strconv.FormatInt(size, 10))
		}

		return nil
	})
}

// SaveToDisk writes the zip to path on disk, replacing any file there. Like
// [Zip.Response], it checks every file before it writes anything.
func (z *Zip) SaveToDisk(ctx context.Context, disk *storage.Disk, path string) error {
	entries, err := z.resolve(ctx)
	if err != nil {
		return err
	}

	zipped, zipping := io.Pipe()
	written := make(chan error, 1)
	go func() {
		err := z.write(ctx, zipping, entries)
		zipping.CloseWithError(err)
		written <- err
	}()

	err = disk.WriteStream(ctx, path, zipped)
	// Unblocks the writer when WriteStream stopped reading before the end.
	_ = zipped.Close()
	writeErr := <-written
	if err != nil {
		return fmt.Errorf("zipstream: saving %s: %w", path, err)
	}

	return writeErr
}

func (z *Zip) resolve(ctx context.Context) ([]entry, error) {
	var entries []entry
	for _, source := range z.sources {
		found, err := source(ctx)
		if err != nil {
			return nil, err
		}
		entries = append(entries, found...)
	}

	now := date.Now(ctx)
	for i := range entries {
		name, err := entryName(entries[i].name)
		if err != nil {
			return nil, err
		}
		entries[i].name = name
		if entries[i].modified.IsZero() {
			entries[i].modified = now
		}
	}

	return settleConflicts(entries, z.cfg.Conflict, z.cfg.CaseInsensitiveConflicts), nil
}

func (z *Zip) write(ctx context.Context, w io.Writer, entries []entry) error {
	return writeZip(w, entries, z.cfg.Method, func(dst io.Writer, e entry) error {
		return copyEntry(ctx, dst, e)
	})
}
