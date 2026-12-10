package clockwork_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/routing"
	"go.laravel.com/sms"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/momotombodevs/laravel-go/clockwork"
)

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	// laravel.Run makes the application's logger slog's default, which the
	// test client doesn't do, so these handlers log through it directly.
	var logger *slog.Logger
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:       []db.Driver{sqlite.Driver},
		Packages:      []laravel.Package{clockwork.New()},
		QueryListener: clockwork.RecordQuery,
		LogHandler: func(next slog.Handler, _ *config.Env) (slog.Handler, error) {
			logger = slog.New(next)

			return next, nil
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/users", func(*web.Request) *web.Response {
					return web.Text("users")
				})
				route.Get("/query", func(r *web.Request) *web.Response {
					answer, err := db.SelectOne[int](r, "select ? + 1", 41)
					if err != nil {
						return web.Fail(err)
					}

					return web.JSON(answer)
				})
				route.Get("/log", func(r *web.Request) *web.Response {
					logger.InfoContext(r, "Order shipped", "order", 7)
					logger.WarnContext(r, "Stock is low")
					logger.DebugContext(r, "Cache warmed", slog.Group("cache", "keys", 3))
					logger.Info("Logged without the request")

					return web.Text("logged")
				})
				route.Get("/cache", func(r *web.Request) *web.Response {
					if _, _, err := cache.Get[string](r, "greeting"); err != nil {
						return web.Fail(err)
					}

					return web.Text("looked up")
				})
				route.Get("/forgot", func(r *web.Request) *web.Response {
					reset := resetLink{url: "https://example.com/reset-password/SECRETTOKEN123?email=taylor%40example.com"}
					if err := mail.To(mail.Address{Email: "taylor@example.com"}).Send(r, reset); err != nil {
						return web.Fail(err)
					}

					return web.Text("sent")
				})
				route.Get("/text", func(r *web.Request) *web.Response {
					if err := sms.To("+15555550123").Send(r, "Your sign-in code is SECRETCODE913642"); err != nil {
						return web.Fail(err)
					}

					return web.Text("sent")
				})
				route.Get("/log/long", func(r *web.Request) *web.Response {
					logger.InfoContext(r, strings.Repeat("é", 12_000))

					return web.Text("logged")
				})
				route.Get("/slow/{name}", func(r *web.Request) *web.Response {
					name := r.PathValue("name")
					logger.InfoContext(r, name+" started")
					time.Sleep(20 * time.Millisecond)
					if _, err := db.SelectOne[string](r, "select '"+name+"'"); err != nil {
						return web.Fail(err)
					}
					logger.InfoContext(r, name+" finished")

					return web.Text(name)
				}).Where("name", routing.In("first", "second"))
			},
			API: func(route *routing.Router, _ *config.Config) {
				route.Post("/orders", func(*web.Request) *web.Response {
					return web.NoContent()
				})
			},
		},
	}, with...)
}

type resetLink struct {
	url string
}

func (m resetLink) Build() mail.Message {
	return mail.Message{
		Subject: "Reset your password",
		Text:    "Reset it at " + m.url,
		HTML:    `<a href="` + m.url + `">Reset your password</a>`,
	}
}

func clockworkID(t testing.TB, res *webtest.Response) string {
	t.Helper()

	id := res.Header.Get("X-Clockwork-Id")
	if id == "" {
		t.Fatalf("the response has no X-Clockwork-Id header: %d %s", res.Status, res.Body)
	}

	return id
}

func recorded(t testing.TB, client *laraveltest.Client, id string) map[string]any {
	t.Helper()

	return client.Get("/__clockwork/" + id).AssertOK().JSON[map[string]any]()
}

func idsOf(t testing.TB, res *webtest.Response) []string {
	t.Helper()

	var ids []string
	for _, request := range res.AssertOK().JSON[[]map[string]any]() {
		ids = append(ids, request["id"].(string))
	}

	return ids
}
