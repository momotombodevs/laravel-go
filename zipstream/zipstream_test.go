package zipstream_test

import (
	"archive/zip"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"

	"github.com/momotombodevs/laravel-go/zipstream"
)

func TestTheDownloadHoldsFilesFromEverySource(t *testing.T) {
	invoice := localFile(t, "invoice.pdf", "%PDF invoice")
	client := newApp(t, serveDownload(func(zip *zipstream.Zip) *zipstream.Zip {
		return zip.
			Add(invoice, "").
			Add(invoice, "billing/2026.pdf").
			AddFromDisk(storage.Use("local"), "exports/orders.csv", "").
			AddFromDisk(storage.Use("local"), "exports/orders.csv", "Orders 2026.csv").
			AddDirectoryFromDisk(storage.Use("local"), "reports", "").
			AddDirectoryFromDisk(storage.Use("local"), "reports/", "archive").
			AddRaw("hello", "notes/hello.txt")
	}))
	put(t, client, "exports/orders.csv", "id,total\n1,42\n")
	put(t, client, "reports/summary.txt", "summary")
	put(t, client, "reports/2026/january.csv", "january")

	res := client.Get("/download").
		AssertOK().
		AssertDownload("package.zip").
		AssertHeader("Content-Type", "application/zip")

	got := listing(unzip(t, res.Body))
	slices.Sort(got)
	want := []string{
		"2026/january.csv=january",
		"Orders 2026.csv=id,total\n1,42\n",
		"archive/2026/january.csv=january",
		"archive/summary.txt=summary",
		"billing/2026.pdf=%PDF invoice",
		"invoice.pdf=%PDF invoice",
		"notes/hello.txt=hello",
		"orders.csv=id,total\n1,42\n",
		"summary.txt=summary",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the zip holds\n%q\nwant\n%q", got, want)
	}
}

func TestAStoredZipAnnouncesItsExactLength(t *testing.T) {
	large := strings.Repeat("0123456789abcdef", 256<<10)
	tests := map[string]func(zip *zipstream.Zip) *zipstream.Zip{
		"no files": func(zip *zipstream.Zip) *zipstream.Zip { return zip },
		"one raw file": func(zip *zipstream.Zip) *zipstream.Zip {
			return zip.AddRaw("hello", "hello.txt")
		},
		"an empty file": func(zip *zipstream.Zip) *zipstream.Zip {
			return zip.AddRaw("", "empty.txt")
		},
		"names beyond ASCII": func(zip *zipstream.Zip) *zipstream.Zip {
			return zip.AddRaw("hola", "informes/año-2026/niño ☺.txt")
		},
		"a 4 MiB disk file": func(zip *zipstream.Zip) *zipstream.Zip {
			return zip.AddFromDisk(storage.Use("local"), "large.bin", "")
		},
		"many files": func(zip *zipstream.Zip) *zipstream.Zip {
			for i := range 300 {
				zip.AddRaw(strings.Repeat("x", i), "files/"+strings.Repeat("n", i%40)+".txt")
			}
			return zip.AddDirectoryFromDisk(storage.Use("local"), "", "disk")
		},
	}

	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			client := newApp(t, serveDownload(build))
			put(t, client, "large.bin", large)

			res := client.Get("/download").AssertOK()

			assertExactLength(t, res)
			for _, file := range unzip(t, res.Body) {
				if file.Method != zip.Store {
					t.Fatalf("%s is compressed with method %d, want stored", file.Name, file.Method)
				}
			}
		})
	}
}

func TestOnlyAZipUnder4GiBAnnouncesItsLength(t *testing.T) {
	tests := map[string]struct {
		size       int64
		wantLength bool
	}{
		"just under 4 GiB": {size: 4<<30 - 1<<20, wantLength: true},
		"4 GiB":            {size: 4 << 30, wantLength: false},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			sparse := filepath.Join(t.TempDir(), "sparse.bin")
			if err := os.WriteFile(sparse, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(sparse, test.size); err != nil {
				t.Fatal(err)
			}

			res := newApp(t, serveDownload(func(zip *zipstream.Zip) *zipstream.Zip { return zip.Add(sparse, "") })).
				Head("/download").
				AssertOK()

			length, err := strconv.ParseInt(res.Header.Get("Content-Length"), 10, 64)
			switch {
			case res.Body != "":
				t.Fatalf("a HEAD request got %d bytes of body", len(res.Body))
			case !test.wantLength && err == nil:
				t.Fatalf("a zip of %d bytes of files announces Content-Length %d", test.size, length)
			case test.wantLength && (err != nil || length <= test.size || length >= 4<<30):
				t.Fatalf("a zip of %d bytes of files announces Content-Length %q", test.size, res.Header.Get("Content-Length"))
			}
		})
	}
}

func TestDeflateMakesASmallerZipWithoutALength(t *testing.T) {
	contents := strings.Repeat("the same line again\n", 10_000)
	build := func(zip *zipstream.Zip) *zipstream.Zip { return zip.AddRaw(contents, "lines.txt") }

	for name, option := range map[string]laraveltest.Option{
		"from the environment": laraveltest.Env(map[string]string{"ZIPSTREAM_COMPRESSION_METHOD": "deflate"}),
		"from a configure function": laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			options.Packages = []laravel.Package{zipstream.New(func(cfg *zipstream.Config) { cfg.Method = zip.Deflate })}
		}),
	} {
		t.Run(name, func(t *testing.T) {
			res := newApp(t, serveDownload(build), option).Get("/download").
				AssertOK().
				AssertHeaderMissing("Content-Length")

			files := unzip(t, res.Body)
			if len(files) != 1 || files[0].Method != zip.Deflate || files[0].Contents != contents {
				t.Fatalf("got %d files, the first compressed with method %d, want lines.txt deflated", len(files), files[0].Method)
			}
			if len(res.Body) >= len(contents)/10 {
				t.Fatalf("the zip has %d bytes for %d bytes of repeated lines", len(res.Body), len(contents))
			}
		})
	}
}

func TestTurningOffSizePredictionSendsNoLength(t *testing.T) {
	client := newApp(t,
		serveDownload(func(zip *zipstream.Zip) *zipstream.Zip { return zip.AddRaw("hello", "hello.txt") }),
		laraveltest.Env(map[string]string{"ZIPSTREAM_PREDICT_SIZE": "false"}),
	)

	res := client.Get("/download").AssertOK().AssertHeaderMissing("Content-Length")

	if got := listing(unzip(t, res.Body)); !slices.Equal(got, []string{"hello.txt=hello"}) {
		t.Fatalf("the zip holds %q", got)
	}
}

func TestAMissingFileAnswersWithAnErrorInsteadOfADownload(t *testing.T) {
	tests := map[string]func(zip *zipstream.Zip) *zipstream.Zip{
		"a local file": func(zip *zipstream.Zip) *zipstream.Zip {
			return zip.AddRaw("sent first", "first.txt").Add(filepath.Join(t.TempDir(), "missing.pdf"), "")
		},
		"a disk file": func(zip *zipstream.Zip) *zipstream.Zip {
			return zip.AddRaw("sent first", "first.txt").AddFromDisk(storage.Use("local"), "missing.csv", "")
		},
	}

	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			res := newApp(t, serveDownload(build)).Get("/download").
				AssertInternalServerError().
				AssertError(fs.ErrNotExist).
				AssertReported(fs.ErrNotExist).
				AssertHeaderMissing("Content-Disposition")

			if strings.HasPrefix(res.Body, "PK") {
				t.Fatal("the error response starts like a zip")
			}
		})
	}
}

func TestALocalDirectoryIsNotAFile(t *testing.T) {
	directory := t.TempDir()

	newApp(t, serveDownload(func(zip *zipstream.Zip) *zipstream.Zip { return zip.Add(directory, "") })).
		Get("/download").
		AssertInternalServerError().
		AssertHeaderMissing("Content-Disposition")
}

func TestARelativeLocalPathResolvesAgainstTheBasePath(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "resources"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "resources", "terms.txt"), []byte("terms"), 0o600); err != nil {
		t.Fatal(err)
	}

	res := newApp(t,
		laraveltest.Env(map[string]string{"APP_BASE_PATH": base}),
		serveDownload(func(zip *zipstream.Zip) *zipstream.Zip { return zip.Add("resources/terms.txt", "") }),
	).Get("/download").AssertOK()

	if got := listing(unzip(t, res.Body)); !slices.Equal(got, []string{"terms.txt=terms"}) {
		t.Fatalf("the zip holds %q", got)
	}
}

func TestADirectoryWithNoFilesAddsNothing(t *testing.T) {
	res := newApp(t, serveDownload(func(zip *zipstream.Zip) *zipstream.Zip {
		return zip.AddDirectoryFromDisk(storage.Use("local"), "nothing-here", "").AddRaw("hello", "hello.txt")
	})).Get("/download").AssertOK()

	if got := listing(unzip(t, res.Body)); !slices.Equal(got, []string{"hello.txt=hello"}) {
		t.Fatalf("the zip holds %q", got)
	}
}

func TestFilesWithTheSamePathFollowTheConflictStrategy(t *testing.T) {
	build := func(zip *zipstream.Zip) *zipstream.Zip {
		return zip.AddRaw("first", "a.txt").AddRaw("second", "A.TXT").AddRaw("third", "a.txt")
	}
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"skip by default", map[string]string{}, []string{"a.txt=first"}},
		{"replace", map[string]string{"ZIPSTREAM_CONFLICT_STRATEGY": "replace"}, []string{"a.txt=third"}},
		{"rename", map[string]string{"ZIPSTREAM_CONFLICT_STRATEGY": "rename"}, []string{"a.txt=first", "A_1.TXT=second", "a_2.txt=third"}},
		{"skip with case", map[string]string{"ZIPSTREAM_CASE_INSENSITIVE_CONFLICTS": "false"}, []string{"a.txt=first", "A.TXT=second"}},
		{
			"rename with case",
			map[string]string{"ZIPSTREAM_CONFLICT_STRATEGY": "rename", "ZIPSTREAM_CASE_INSENSITIVE_CONFLICTS": "false"},
			[]string{"a.txt=first", "A.TXT=second", "a_1.txt=third"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			res := newApp(t, serveDownload(build), laraveltest.Env(test.env)).Get("/download").AssertOK()

			assertExactLength(t, res)
			if got := listing(unzip(t, res.Body)); !slices.Equal(got, test.want) {
				t.Fatalf("the zip holds %q, want %q", got, test.want)
			}
		})
	}
}

func TestNamesCantClimbOutOfTheExtractFolder(t *testing.T) {
	res := newApp(t, serveDownload(func(zip *zipstream.Zip) *zipstream.Zip {
		return zip.
			AddRaw("climbs", "../../.bashrc").
			AddRaw("absolute", "/etc/passwd").
			AddRaw("windows", `reports\2026\january.csv`).
			AddRaw("dots", "a/./b/../c.txt")
	})).Get("/download").AssertOK()

	got := listing(unzip(t, res.Body))
	want := []string{".bashrc=climbs", "etc/passwd=absolute", "reports/2026/january.csv=windows", "a/c.txt=dots"}
	if !slices.Equal(got, want) {
		t.Fatalf("the zip holds %q, want %q", got, want)
	}
}

func TestANameThatCantNameAFileAnswersWithAnError(t *testing.T) {
	for name, entry := range map[string]string{
		"empty":             "",
		"only dots":         "../..",
		"control character": "bad\x00name.txt",
		"invalid UTF-8":     "bad\xffname.txt",
	} {
		t.Run(name, func(t *testing.T) {
			newApp(t, serveDownload(func(zip *zipstream.Zip) *zipstream.Zip { return zip.AddRaw("x", entry) })).
				Get("/download").
				AssertInternalServerError().
				AssertHeaderMissing("Content-Disposition")
		})
	}
}

func TestFilesKeepTheirModifiedTime(t *testing.T) {
	invoice := localFile(t, "invoice.pdf", "%PDF")
	modified := time.Date(2026, time.March, 14, 15, 9, 26, 0, time.UTC)
	if err := os.Chtimes(invoice, modified, modified); err != nil {
		t.Fatal(err)
	}
	client := newApp(t, serveDownload(func(zip *zipstream.Zip) *zipstream.Zip {
		return zip.Add(invoice, "").AddRaw("hello", "hello.txt")
	})).Freeze()

	files := unzip(t, client.Get("/download").AssertOK().Body)

	if !files[0].Modified.Equal(modified) {
		t.Errorf("invoice.pdf was modified at %v, want %v", files[0].Modified, modified)
	}
	if now := client.Now().Truncate(time.Second); !files[1].Modified.Equal(now) {
		t.Errorf("hello.txt was modified at %v, want the current time %v", files[1].Modified, now)
	}
}

func TestSaveToDiskReplacesTheFileOnTheDisk(t *testing.T) {
	client := newApp(t)
	put(t, client, "exports/orders.csv", "id,total\n1,42\n")
	put(t, client, "archives/orders.zip", "an older zip")

	err := zipstream.From(client.Context()).Create("orders.zip").
		AddFromDisk(storage.Use("local"), "exports/orders.csv", "").
		AddRaw("hello", "hello.txt").
		SaveToDisk(client.Context(), storage.Use("local"), "archives/orders.zip")
	if err != nil {
		t.Fatal(err)
	}

	saved, err := storage.Use("local").Get(client.Context(), "archives/orders.zip")
	if err != nil {
		t.Fatal(err)
	}
	got := listing(unzip(t, string(saved)))
	if want := []string{"orders.csv=id,total\n1,42\n", "hello.txt=hello"}; !slices.Equal(got, want) {
		t.Fatalf("the saved zip holds %q, want %q", got, want)
	}
}

func TestSaveToDiskWritesNothingWhenAFileIsMissing(t *testing.T) {
	client := newApp(t)

	err := zipstream.From(client.Context()).Create("orders.zip").
		AddRaw("hello", "hello.txt").
		AddFromDisk(storage.Use("local"), "missing.csv", "").
		SaveToDisk(client.Context(), storage.Use("local"), "archives/orders.zip")

	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want an error matching fs.ErrNotExist", err)
	}
	client.Disk("local").AssertMissing("archives/orders.zip")
}

func TestSaveToDiskRefusesAPathOutsideTheDisk(t *testing.T) {
	client := newApp(t)

	err := zipstream.From(client.Context()).Create("orders.zip").
		AddRaw("hello", "hello.txt").
		SaveToDisk(client.Context(), storage.Use("local"), "../orders.zip")

	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("got %v, want an error matching fs.ErrInvalid", err)
	}
}

func TestAnUnusableSettingStopsTheApplication(t *testing.T) {
	tests := map[string]struct {
		env       map[string]string
		configure func(cfg *zipstream.Config)
		want      string
	}{
		"an unknown compression method": {
			env:  map[string]string{"ZIPSTREAM_COMPRESSION_METHOD": "bzip2"},
			want: "ZIPSTREAM_COMPRESSION_METHOD",
		},
		"an unknown conflict strategy": {
			env:  map[string]string{"ZIPSTREAM_CONFLICT_STRATEGY": "overwrite"},
			want: "ZIPSTREAM_CONFLICT_STRATEGY",
		},
		"a method set in code that zips can't use": {
			configure: func(cfg *zipstream.Config) { cfg.Method = 99 },
			want:      "Config.Method",
		},
		"a conflict set in code that doesn't exist": {
			configure: func(cfg *zipstream.Config) { cfg.Conflict = 7 },
			want:      "Config.Conflict",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var configure []func(cfg *zipstream.Config)
			if test.configure != nil {
				configure = append(configure, test.configure)
			}

			_, err := laravel.New(laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(test.env),
				Packages: []laravel.Package{zipstream.New(configure...)},
			})

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got %v, want an error naming %s", err, test.want)
			}
		})
	}
}
