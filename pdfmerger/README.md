# PDF Merger for Laravel Go

Merge PDF files in a [Laravel Go](https://laravel.com/go) application: whole documents or selected pages, from paths, bytes, or storage disks, in the order you give them. Save the merged PDF to a file or a disk, send it as a download, or show it in the browser. Page selections such as `"1-3, 7"` are parsed and checked, and a page a document doesn't have is an error rather than a broken file. The PDF work is done by [pdfcpu](https://github.com/pdfcpu/pdfcpu), in pure Go.

A Go port of [`webklex/laravel-pdfmerger`](https://github.com/Webklex/laravel-pdfmerger). Community package, not affiliated with Laravel.

## Installation

```shell
go get github.com/momotombodevs/laravel-go/pdfmerger
```

Then add the package to `Packages` in `bootstrap/app.go`:

```go
package bootstrap

import (
	"github.com/momotombodevs/laravel-go/pdfmerger"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{pdfmerger.New()},
		// ...
	}
}
```

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `PDFMERGER_FILE_NAME` | `merged.pdf` | The name of a merged PDF that is downloaded or shown without a name of its own. |
| `PDFMERGER_MAX_FILE_SIZE` | `33554432` (32 MiB) | The largest PDF, in bytes, that `Path` and `Disk` read. Larger files fail with `ErrTooLarge`. |

To set a value in code instead, pass a function to `New`. It runs after the package reads the environment:

```go
Packages: []laravel.Package{
	pdfmerger.New(func(cfg *pdfmerger.Config) {
		cfg.MaxFileSize = 64 << 20
	}),
},
```

A maximum file size below 1, or an empty file name, stops the application at startup with an error that names the variable to fix.

## Usage

`pdfmerger.From(r)` returns the merger the application installed. Its `Merge` method takes the documents to merge, each with the pages to take from it, and returns the merged PDF:

```go
package cases

import (
	"github.com/momotombodevs/laravel-go/pdfmerger"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

func Download(r *web.Request) *web.Response {
	// Verify that the user may see this case...

	id := r.PathValue("case")
	merged, err := pdfmerger.From(r).Merge(r,
		pdfmerger.Disk(storage.Use("local"), "invoices/"+id+".pdf", pdfmerger.All()),
		pdfmerger.Disk(storage.Use("local"), "annexes/"+id+".pdf", pdfmerger.PageList(1, 3)),
	)
	if err != nil {
		return web.Fail(err)
	}

	return merged.Download("case-" + id + ".pdf")
}
```

Jobs and commands pass the `ctx` they receive: `pdfmerger.From(ctx).Merge(ctx, ...)`. Outside an application, `pdfmerger.New().Merge(ctx, ...)` merges with the default settings.

### Documents

| Function | Reads |
| --- | --- |
| `pdfmerger.Path(path, pages)` | A file, relative to the working directory. The equivalent of `addPDF`. |
| `pdfmerger.Bytes(content, pages)` | A PDF in memory, such as one a PDF renderer generated. The equivalent of `addString`. |
| `pdfmerger.Disk(disk, path, pages)` | A file on a [storage disk](https://laravel.com/go/docs/filesystem), such as `storage.Use("s3")`. |

Never build a `Path` from request input. Read users' files with `Disk`: a disk path that starts with `/` or contains a `..` segment fails with an error that matches `fs.ErrInvalid`, and a missing file fails with one that matches `fs.ErrNotExist`. `Path` and `Disk` refuse a file larger than `PDFMERGER_MAX_FILE_SIZE`; `Bytes` takes what it's given.

### Selecting pages

Pages count from 1 and go into the merged PDF in the order you select them. A page may be selected more than once, but a selection takes at most as many pages as the document has, so a selection from a request can't multiply a large document in memory:

```go
pdfmerger.All()              // every page, in the document's own order
pdfmerger.PageList(3, 1)     // page 3, then page 1
pdfmerger.PageRange(2, 5)    // pages 2, 3, 4, and 5
pdfmerger.ParsePages("1-3, 7") // pages 1, 2, 3, and 7
```

`ParsePages` reads `"all"`, lists, ranges, and mixes of them. Anything else, including text over 1024 bytes, fails with `ErrInvalidPages`, so you may check a selection that comes from a request:

```go
func Preview(r *web.Request) *web.Response {
	pages, err := pdfmerger.ParsePages(r.URL.Query().Get("pages"))
	if err != nil {
		return web.Invalid("pages", "Use all, a list such as 1, 3, or a range such as 2-5.")
	}

	merged, err := pdfmerger.From(r).Merge(r, pdfmerger.Disk(storage.Use("local"), "contract.pdf", pages))
	if err != nil {
		return web.Fail(err)
	}

	return merged.Inline("")
}
```

Pages keep their content, their size, and the fonts they inherit from their document.

### Getting the result

```go
merged.PageCount()                                        // 7
merged.Bytes()                                            // the merged PDF
merged.Save("storage/app/case-files/7.pdf")               // a file
merged.SaveToDisk(r, storage.Use("s3"), "case-files/7.pdf") // a storage disk
return merged.Download("case-7.pdf")                      // the browser saves it
return merged.Inline("Case 7.pdf")                        // the browser shows it
```

`Save` creates the file's directory when it is missing, and makes the file readable by its owner only, since merged documents are often private. `Download` and `Inline` send `Content-Type: application/pdf`, and pass `""` to use `PDFMERGER_FILE_NAME`. A name with characters beyond ASCII reaches the browser intact, with an ASCII fallback for old browsers.

To show the PDF inside a page, point an `iframe` at a route that returns `Inline`:

```html
<iframe src="/cases/{{.ID}}/preview?pages=all" title="Case file"></iframe>
```

### Duplex printing

`DuplexMerge` merges like `Merge`, and adds a blank page after each document but the last whose selected pages end on an odd page, so every document starts on a new sheet when printed on both sides. The blank page has the size of the page before it:

```go
merged, err := pdfmerger.From(r).DuplexMerge(r, invoice, annex, contract)
```

### Errors

An error names the document that caused it, by its path, or by its position for `Bytes`, such as `pdfmerger: document 2: page 3 does not exist in a document of 2 pages`.

| Error | When |
| --- | --- |
| `ErrNothingToMerge` | `Merge` was given no documents. |
| `*PageError` | A selected page doesn't exist; `Page` and `PageCount` say which. |
| `ErrInvalidPages` | A selection lists no pages, runs backwards (`PageRange(3, 1)`), or `ParsePages` can't read it. |
| `ErrUnreadable` | A document isn't a readable PDF, including an encrypted PDF that needs a password. |
| `ErrTooLarge` | `Path` or `Disk` found a file over `PDFMERGER_MAX_FILE_SIZE`. |

Canceling the context stops a merge with the context's error.

## Differences from the PHP package

- One call instead of a stateful object: `Merge(ctx, documents...)` replaces `init`, `addPDF`, `addString`, and `merge`, and returns errors instead of throwing. `Download(name)` and `Inline(name)` replace `setFileName` with `download` and `stream`, and `Bytes` replaces `output`.
- Pages are copied as they are, so each keeps its own size. The PHP package's orientation arguments aren't ported.
- Page selections are checked: a missing page, an empty selection, or unreadable text is an error.
- Documents can come from storage disks, and the merged PDF can be saved to one.
- pdfcpu runs with its built-in settings, so merging never writes pdfcpu's configuration directory to the server's disk.

## Testing

```shell
GOWORK=off go test -race ./...
```

## License

The MIT License (MIT). See [LICENSE.md](LICENSE.md) for more information.
