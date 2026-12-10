package chunkupload

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/web"
)

// Client is the chunk protocol of a JavaScript upload library. Receive
// detects it from each request; pass clients to Receive to accept only
// those.
type Client int

const (
	// Resumable is Resumable.js, which sends resumableChunkNumber,
	// resumableTotalChunks, and resumableIdentifier with each chunk, and asks
	// whether a chunk is already stored with a GET request (testChunks).
	Resumable Client = iota + 1
	// Flow is Flow.js, which sends flowChunkNumber, flowTotalChunks, and
	// flowIdentifier, and tests chunks as Resumable.js does.
	Flow
	// SimpleUploader is simple-uploader.js (and vue-simple-uploader), which
	// sends chunkNumber, totalChunks, and identifier, and tests chunks as
	// Resumable.js does.
	SimpleUploader
	// Dropzone is Dropzone with chunking: true, which sends dzuuid,
	// dzchunkindex, and dztotalchunkcount.
	Dropzone
	// ContentRange is any client that sends each chunk with a Content-Range
	// header, like blueimp jQuery-File-Upload with maxChunkSize.
	ContentRange
)

const maxIdentifier = 255

type numbered struct {
	client                          Client
	name                            string
	number, total, identifier, size string
	first                           int64
}

var numberedClients = []numbered{
	{Resumable, "resumable", "resumableChunkNumber", "resumableTotalChunks", "resumableIdentifier", "resumableTotalSize", 1},
	{Flow, "flow", "flowChunkNumber", "flowTotalChunks", "flowIdentifier", "flowTotalSize", 1},
	{Dropzone, "dropzone", "dzchunkindex", "dztotalchunkcount", "dzuuid", "dztotalfilesize", 0},
	{SimpleUploader, "simple-uploader", "chunkNumber", "totalChunks", "identifier", "totalSize", 1},
}

// chunk is one piece of an upload, as the client describes it. A numbered
// protocol counts its units in chunks and Content-Range counts them in
// bytes, so a chunk holds the units start through end of total.
type chunk struct {
	client, identifier string
	start, end, total  int64
	declaredSize       int64
}

func parse(field func(name string) string, contentRange string, upload *web.Upload, clients []Client) (ch chunk, found bool, err error) {
	accepts := func(c Client) bool { return len(clients) == 0 || slices.Contains(clients, c) }

	if contentRange != "" && upload != nil && accepts(ContentRange) {
		ch, err = parseContentRange(contentRange, upload)

		return ch, true, err
	}

	for _, p := range numberedClients {
		if accepts(p.client) && field(p.number) != "" && field(p.total) != "" && field(p.identifier) != "" {
			ch, err = p.parse(field)

			return ch, true, err
		}
	}

	return chunk{}, false, nil
}

func (p numbered) parse(field func(name string) string) (chunk, error) {
	identifier := field(p.identifier)
	if len(identifier) > maxIdentifier {
		return chunk{}, web.Errorf(http.StatusBadRequest, "The %s field may not be longer than %d characters.", p.identifier, maxIdentifier)
	}
	total, err := whole(p.total, field(p.total), 1, 1<<62)
	if err != nil {
		return chunk{}, err
	}
	number, err := whole(p.number, field(p.number), p.first, total+p.first-1)
	if err != nil {
		return chunk{}, err
	}
	var declaredSize int64
	if declared := field(p.size); declared != "" {
		if declaredSize, err = whole(p.size, declared, 0, 1<<62); err != nil {
			return chunk{}, err
		}
	}
	index := number - p.first

	return chunk{client: p.name, identifier: identifier, start: index, end: index, total: total, declaredSize: declaredSize}, nil
}

// The client names no upload, so the file's name and size identify it.
func parseContentRange(header string, upload *web.Upload) (chunk, error) {
	invalid := web.Errorf(http.StatusBadRequest, "The Content-Range header must look like bytes 0-1023/4096.")
	spec, ok := strings.CutPrefix(header, "bytes ")
	if !ok {
		return chunk{}, invalid
	}
	span, total, ok := strings.Cut(spec, "/")
	if !ok {
		return chunk{}, invalid
	}
	first, last, ok := strings.Cut(span, "-")
	if !ok {
		return chunk{}, invalid
	}
	var bounds [3]int64
	for i, text := range []string{first, last, total} {
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil || n < 0 {
			return chunk{}, invalid
		}
		bounds[i] = n
	}
	start, end, size := bounds[0], bounds[1], bounds[2]
	if start > end || end >= size {
		return chunk{}, invalid
	}
	if upload.Size != end-start+1 {
		return chunk{}, web.Errorf(http.StatusBadRequest, "The chunk has %d bytes, but its Content-Range header says %d.", upload.Size, end-start+1)
	}

	return chunk{
		client:       "content-range",
		identifier:   upload.Name + "\x00" + total,
		start:        start,
		end:          end,
		total:        size,
		declaredSize: size,
	}, nil
}

func whole(name, text string, low, high int64) (int64, error) {
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < low || n > high {
		return 0, web.Errorf(http.StatusBadRequest, "The %s field must be a whole number from %d to %d.", name, low, high)
	}

	return n, nil
}
