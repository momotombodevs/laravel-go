package zipstream

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/config"
	"go.laravel.com/storage"
)

type entry struct {
	name     string
	size     int64
	modified time.Time
	open     func(ctx context.Context) (io.ReadCloser, error)
}

type source func(ctx context.Context) ([]entry, error)

func localFile(file, name string) source {
	return func(ctx context.Context) ([]entry, error) {
		file := file
		if !filepath.IsAbs(file) {
			file = filepath.Join(config.From(ctx).App.BasePath, file)
		}
		info, err := os.Stat(file)
		if err != nil {
			return nil, fmt.Errorf("zipstream: %w", err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("zipstream: %s isn't a file", file)
		}

		return []entry{{
			name:     cmp.Or(name, filepath.Base(file)),
			size:     info.Size(),
			modified: info.ModTime(),
			open:     func(context.Context) (io.ReadCloser, error) { return os.Open(filepath.Clean(file)) },
		}}, nil
	}
}

func diskFile(disk *storage.Disk, file, name string) source {
	return func(ctx context.Context) ([]entry, error) {
		found, err := statDiskFile(ctx, disk, file, cmp.Or(name, path.Base(file)))
		if err != nil {
			return nil, err
		}

		return []entry{found}, nil
	}
}

func diskDirectory(disk *storage.Disk, directory, folder string) source {
	return func(ctx context.Context) ([]entry, error) {
		var found []entry
		for file, err := range disk.AllFiles(ctx, directory) {
			if err != nil {
				return nil, fmt.Errorf("zipstream: listing %s: %w", directory, err)
			}
			stated, err := statDiskFile(ctx, disk, file, path.Join(folder, pathWithin(directory, file)))
			if err != nil {
				return nil, err
			}
			found = append(found, stated)
		}

		return found, nil
	}
}

func pathWithin(directory, file string) string {
	if directory = path.Clean(directory); directory == "." {
		return file
	}

	return strings.TrimPrefix(file, directory+"/")
}

func statDiskFile(ctx context.Context, disk *storage.Disk, file, name string) (entry, error) {
	metadata, err := disk.Stat(ctx, file)
	if err != nil {
		return entry{}, fmt.Errorf("zipstream: %w", err)
	}

	return entry{
		name:     name,
		size:     metadata.Size,
		modified: metadata.LastModified,
		open:     func(ctx context.Context) (io.ReadCloser, error) { return disk.ReadStream(ctx, file) },
	}, nil
}

func raw(content, name string) source {
	return func(context.Context) ([]entry, error) {
		return []entry{{
			name: name,
			size: int64(len(content)),
			open: func(context.Context) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(content)), nil },
		}}, nil
	}
}

// entryName keeps every name inside the folder the zip extracts into, so
// ../../.bashrc becomes .bashrc rather than a path that climbs out of it.
func entryName(name string) (string, error) {
	cleaned := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(name, `\`, "/")), "/")
	if cleaned == "" || len(cleaned) > math.MaxUint16 || !utf8.ValidString(cleaned) || strings.ContainsFunc(cleaned, unicode.IsControl) {
		return "", fmt.Errorf("zipstream: %q can't name a file in a zip: use valid UTF-8, without control characters, of at most 65535 bytes", name)
	}

	return cleaned, nil
}

func settleConflicts(entries []entry, conflict Conflict, caseInsensitive bool) []entry {
	key := func(name string) string {
		if caseInsensitive {
			return strings.ToLower(name)
		}

		return name
	}
	slots := make(map[string]int, len(entries))
	taken := func(name string) bool {
		_, found := slots[key(name)]
		return found
	}

	settled := make([]entry, 0, len(entries))
	for _, e := range entries {
		slot, found := slots[key(e.name)]
		switch {
		case !found:
		case conflict == Skip:
			continue
		case conflict == Replace:
			settled[slot] = e
			continue
		case conflict == Rename:
			e.name = renamed(e.name, taken)
		}
		slots[key(e.name)] = len(settled)
		settled = append(settled, e)
	}

	return settled
}

func renamed(name string, taken func(name string) bool) string {
	extension := path.Ext(name)
	stem := strings.TrimSuffix(name, extension)
	for n := 1; ; n++ {
		if candidate := fmt.Sprintf("%s_%d%s", stem, n, extension); !taken(candidate) {
			return candidate
		}
	}
}
