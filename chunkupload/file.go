package chunkupload

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/gabriel-vasile/mimetype"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

// File is an upload assembled from its chunks. It stays on the package's
// disk, under chunkupload/, until the handler moves it with Store or
// StoreAs, or chunkupload:clear deletes it.
type File struct {
	// Disk is the disk that holds the file: the one Config.Disk names.
	Disk *storage.Disk
	// Path is where the file is on Disk.
	Path string
	// Name is the file's name as the client sent it, without directories.
	// Never use it as a path.
	Name string
	// Size is the file's size in bytes.
	Size int64
	// ContentType is the file's MIME type, like "image/png", detected from
	// its bytes as web.Upload.ContentType does.
	ContentType string

	extension string
}

// Store moves the file to directory on disk under a random name, with the
// extension that its bytes call for, and returns its new path. Pass "" for
// directory to store the file at the disk's root.
func (f *File) Store(ctx context.Context, disk *storage.Disk, directory string) (string, error) {
	return f.StoreAs(ctx, disk, directory, rand.Text()+f.extension)
}

// StoreAs moves the file to directory/name on disk, replacing any file
// there, and returns its new path. Don't pass the client's Name as name.
func (f *File) StoreAs(ctx context.Context, disk *storage.Disk, directory, name string) (string, error) {
	destination := path.Join(directory, name)
	if err := f.Disk.MoveToDisk(ctx, f.Path, disk, destination); err != nil {
		return "", fmt.Errorf("chunkupload: move %s: %w", f.Path, err)
	}

	return destination, nil
}

func (c *ChunkUpload) whole(ctx context.Context, upload *web.Upload) (*File, error) {
	content, err := upload.Open()
	if err != nil {
		return nil, fmt.Errorf("chunkupload: open upload: %w", err)
	}
	defer content.Close()

	return c.write(ctx, content, upload.Name)
}

func (c *ChunkUpload) assemble(ctx context.Context, parts []part, name string) (*File, error) {
	disk := c.disk()
	readers := make([]io.Reader, len(parts))
	opened := make([]*partReader, len(parts))
	for i, p := range parts {
		opened[i] = &partReader{ctx: ctx, disk: disk, part: p}
		readers[i] = opened[i]
	}
	defer func() {
		for _, r := range opened {
			_ = r.close()
		}
	}()

	return c.write(ctx, io.MultiReader(readers...), name)
}

func (c *ChunkUpload) write(ctx context.Context, content io.Reader, name string) (*File, error) {
	measured := &measuredReader{reader: content, limit: c.cfg.MaxSize}
	file := &File{Disk: c.disk(), Path: root + "/" + rand.Text(), Name: name}
	if err := file.Disk.WriteStream(ctx, file.Path, measured); err != nil {
		if errors.Is(err, errTooLarge) {
			return nil, c.tooLarge()
		}

		return nil, fmt.Errorf("chunkupload: write file: %w", err)
	}

	detected := mimetype.Detect(measured.head)
	file.Size = measured.size
	file.ContentType, _, _ = strings.Cut(detected.String(), ";")
	file.extension = detected.Extension()

	return file, nil
}

var errTooLarge = errors.New("chunkupload: the file is larger than the maximum size")

// measuredReader counts the bytes it reads and keeps the first ones, so
// the file's size and type come from one pass over its chunks.
type measuredReader struct {
	reader io.Reader
	limit  int64
	size   int64
	head   []byte
}

const headSize = 3072

func (m *measuredReader) Read(p []byte) (int, error) {
	n, err := m.reader.Read(p)
	if room := headSize - len(m.head); room > 0 {
		m.head = append(m.head, p[:min(n, room)]...)
	}
	m.size += int64(n)
	if m.size > m.limit {
		return n, errTooLarge
	}

	return n, err
}

// partReader opens its piece on the first read, so assembling a file holds
// one piece open at a time.
type partReader struct {
	ctx  context.Context
	disk *storage.Disk
	part part
	file *storage.File
}

func (p *partReader) Read(b []byte) (int, error) {
	if p.file == nil {
		file, err := p.disk.ReadStream(p.ctx, p.part.path)
		if err != nil {
			return 0, err
		}
		p.file = file
		if _, err := file.Seek(p.part.skip, io.SeekStart); err != nil {
			return 0, err
		}
	}

	n, err := p.file.Read(b)
	if errors.Is(err, io.EOF) {
		if closeErr := p.close(); closeErr != nil {
			return n, closeErr
		}
	}

	return n, err
}

func (p *partReader) close() error {
	if p.file == nil {
		return nil
	}
	err := p.file.Close()
	p.file = nil

	return err
}
