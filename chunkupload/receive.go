package chunkupload

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

const (
	root       = "chunkupload"
	partSuffix = ".part"
	lockTTL    = time.Hour
)

// Result is what Receive did with a request: it stored a chunk, or it
// assembled the file from the last one.
type Result struct {
	// File is the upload, assembled once its last chunk arrived. It is nil
	// while chunks are still arriving.
	File *File
	// Done is the percentage of the upload received so far, from 0 to 100.
	Done int

	missing bool
}

// Response returns the progress that upload libraries expect after each
// chunk: a 200 response with {"done": 42, "status": true}. To a testChunks
// request about a chunk that isn't stored yet, it answers 204 No Content, so
// the library uploads that chunk.
func (res Result) Response() *web.Response {
	if res.missing {
		return web.NoContent()
	}

	return web.JSON(struct {
		Done   int  `json:"done"`
		Status bool `json:"status"`
	}{res.Done, true})
}

// Receive is From(r).Receive.
func Receive(r *web.Request, field string, clients ...Client) (Result, error) {
	return From(r).Receive(r, field, clients...)
}

// Receive stores the chunk in r's multipart field, and once every chunk of
// the upload has arrived, assembles them into one file on the package's
// disk and returns it in Result.File. Exactly one request receives each
// assembled file, even when chunks arrive in parallel or the client retries
// the last one.
//
// Receive detects the client from the request. Pass clients to accept only
// those; a request that none of them describes is a whole file, which
// Receive returns at once.
//
// A GET request is a Resumable.js, Flow.js, or simple-uploader.js testChunks
// request, which Result.Response answers.
//
// Uploads belong to the logged-in user, or to the session for a guest, so
// nobody else can add chunks to them or finish them. Receive fails with a
// *web.Error for a request it refuses: 400 for a malformed chunk, 401 for a
// request with neither a user nor a session, and 413 for a file larger than
// Config.MaxSize. Pass any error to web.Fail.
func (c *ChunkUpload) Receive(r *web.Request, field string, clients ...Client) (Result, error) {
	owner, err := ownerOf(r)
	if err != nil {
		return Result{}, err
	}

	if r.Method == http.MethodGet {
		ch, found, err := parse(r.URL.Query().Get, "", nil, clients)
		if err != nil {
			return Result{}, err
		}
		if !found {
			return Result{}, web.Errorf(http.StatusBadRequest, "The request doesn't describe a chunk.")
		}

		return c.test(r, directory(owner, ch), ch)
	}

	form, err := r.Bind[map[string]any]()
	if err != nil {
		return Result{}, err
	}
	upload, _ := form[field].(*web.Upload)
	if upload == nil {
		return Result{}, web.Errorf(http.StatusBadRequest, "The request has no file in its %s field.", field)
	}
	if upload.Size > c.cfg.MaxSize {
		return Result{}, c.tooLarge()
	}

	text := func(name string) string {
		value, _ := form[name].(string)
		return value
	}
	ch, found, err := parse(text, r.Header.Get("Content-Range"), upload, clients)
	if err != nil {
		return Result{}, err
	}
	if !found {
		file, err := c.whole(r, upload)
		if err != nil {
			return Result{}, err
		}

		return Result{File: file, Done: 100}, nil
	}
	if ch.declaredSize > c.cfg.MaxSize {
		return Result{}, c.tooLarge()
	}

	return c.store(r, directory(owner, ch), ch, upload)
}

func ownerOf(r *web.Request) (string, error) {
	if id := auth.ID(r); id != "" {
		return "user\x00" + id, nil
	}
	if r.HasSession() {
		return "session\x00" + r.Session().ID(), nil
	}

	return "", web.Errorf(http.StatusUnauthorized, "Chunked uploads need a logged-in user or a session.")
}

// directory hashes the client's identifier, so it can't name a path, along
// with the owner, so another visitor can't reach the upload.
func directory(owner string, ch chunk) string {
	sum := sha256.Sum256([]byte(owner + "\x00" + ch.client + "\x00" + ch.identifier))

	return root + "/" + hex.EncodeToString(sum[:])
}

func (c *ChunkUpload) disk() *storage.Disk {
	return storage.Use(c.cfg.Disk)
}

func (c *ChunkUpload) tooLarge() error {
	return &web.Error{
		Status:  http.StatusRequestEntityTooLarge,
		Message: fmt.Sprintf("The file may not be larger than %d bytes.", c.cfg.MaxSize),
		Err:     errTooLarge,
	}
}

// abandon deletes an upload that went over the maximum size, so retrying a
// chunk can't make the server copy it again.
func (c *ChunkUpload) abandon(ctx context.Context, dir string) error {
	if err := c.disk().DeleteDirectory(ctx, dir); err != nil {
		return fmt.Errorf("chunkupload: delete chunks: %w", err)
	}

	return c.tooLarge()
}

func (c *ChunkUpload) test(ctx context.Context, dir string, ch chunk) (Result, error) {
	pieces, err := c.pieces(ctx, dir)
	if err != nil {
		return Result{}, err
	}
	_, covered := plan(pieces, ch.total)
	stored := slices.ContainsFunc(pieces, func(p piece) bool { return p.start == ch.start && p.end == ch.end })

	return Result{Done: percent(covered, ch.total), missing: !stored}, nil
}

// store counts the bytes the upload already holds before it writes the
// chunk, so overlapping ranges or a made-up chunk total can't store more
// than the maximum size.
func (c *ChunkUpload) store(r *web.Request, dir string, ch chunk, upload *web.Upload) (Result, error) {
	pieces, err := c.pieces(r, dir)
	if err != nil {
		return Result{}, err
	}
	held := upload.Size
	var replaced []piece
	for _, p := range pieces {
		if p.start == ch.start && p.end == ch.end {
			replaced = append(replaced, p)
			continue
		}
		held += p.size
	}
	if held > c.cfg.MaxSize {
		return Result{}, c.abandon(r, dir)
	}

	file, err := upload.Open()
	if err != nil {
		return Result{}, fmt.Errorf("chunkupload: open chunk: %w", err)
	}
	defer file.Close()
	name := fmt.Sprintf("%s/%d-%d-%d%s", dir, ch.start, ch.end, upload.Size, partSuffix)
	if err := c.disk().WriteStream(r, name, file); err != nil {
		return Result{}, fmt.Errorf("chunkupload: store chunk: %w", err)
	}
	for _, p := range replaced {
		if p.path == name {
			continue
		}
		if err := c.disk().Delete(r, p.path); err != nil {
			return Result{}, fmt.Errorf("chunkupload: replace chunk: %w", err)
		}
	}

	if pieces, err = c.pieces(r, dir); err != nil {
		return Result{}, err
	}
	if _, covered := plan(pieces, ch.total); covered < ch.total {
		return Result{Done: percent(covered, ch.total)}, nil
	}

	return c.finish(r, dir, ch.total, upload.Name)
}

// finish assembles the upload under a lock, and checks again inside it
// that the chunks are still there, so of two requests that each stored a
// last chunk, only one assembles the file. Chunks it fails to delete
// afterwards are reported and left to chunkupload:clear, because failing
// the request would make the client retry and assemble a second copy.
func (c *ChunkUpload) finish(r *web.Request, dir string, total int64, name string) (Result, error) {
	lock := cache.Lock(dir, lockTTL)
	acquired, err := lock.Acquire(r)
	if err != nil {
		return Result{}, fmt.Errorf("chunkupload: lock upload: %w", err)
	}
	if !acquired {
		return Result{Done: 100}, nil
	}
	defer func() { _, _ = lock.Release(r) }()

	pieces, err := c.pieces(r, dir)
	if err != nil {
		return Result{}, err
	}
	parts, covered := plan(pieces, total)
	if covered < total {
		return Result{Done: percent(covered, total)}, nil
	}

	file, err := c.assemble(r, parts, name)
	if errors.Is(err, errTooLarge) {
		return Result{}, c.abandon(r, dir)
	}
	if err != nil {
		return Result{}, err
	}
	if err := c.disk().DeleteDirectory(r, dir); err != nil {
		r.Report(fmt.Errorf("chunkupload: delete the chunks of %s: %w", dir, err))
	}

	return Result{File: file, Done: 100}, nil
}

// piece is a stored chunk. Its name holds the units it covers and its size
// in bytes, so one listing tells how much the upload holds.
type piece struct {
	path             string
	start, end, size int64
}

func (c *ChunkUpload) pieces(ctx context.Context, dir string) ([]piece, error) {
	var pieces []piece
	for name, err := range c.disk().Files(ctx, dir) {
		if err != nil {
			return nil, fmt.Errorf("chunkupload: list chunks: %w", err)
		}
		fields, ok := strings.CutSuffix(path.Base(name), partSuffix)
		if !ok {
			continue
		}
		p := piece{path: name}
		if _, err := fmt.Sscanf(fields, "%d-%d-%d", &p.start, &p.end, &p.size); err != nil {
			continue
		}
		pieces = append(pieces, p)
	}

	return pieces, nil
}

// part is a piece to copy into the file, after skipping the bytes that an
// earlier piece already holds. Only Content-Range pieces overlap, and only
// when a client resends a range with other bounds.
type part struct {
	path string
	skip int64
}

// plan returns the parts that make up the upload, in order, and how many of
// its total units the pieces cover. The parts make up the whole file only
// when the pieces cover every unit.
func plan(pieces []piece, total int64) ([]part, int64) {
	slices.SortFunc(pieces, func(a, b piece) int { return cmp.Compare(a.start, b.start) })

	var parts []part
	var covered, next int64
	for _, p := range pieces {
		start, end := max(p.start, next), min(p.end+1, total)
		if start >= end {
			continue
		}
		parts = append(parts, part{path: p.path, skip: start - p.start})
		covered += end - start
		next = end
	}

	return parts, covered
}

func percent(covered, total int64) int {
	if covered >= total {
		return 100
	}

	return min(int(float64(covered)*100/float64(total)), 99)
}
