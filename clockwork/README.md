# Clockwork for Laravel Go

See what each request of your [Laravel Go](https://laravel.com/go) application did (its status, how long it took, its headers, its database queries and its log entries) in the [Clockwork](https://underground.works/clockwork) browser extension for Chrome and Firefox. The package records each request in memory and serves it in Clockwork's protocol, so the extension shows it in a Clockwork tab of the browser's developer tools.

A Go port of [`itsgoingd/clockwork`](https://github.com/itsgoingd/clockwork). Community package, not affiliated with Laravel.

> [!CAUTION]
> **Never enable Clockwork where real users can reach it.** It serves every recorded request's URL, headers, SQL and log messages to anyone who can reach `/__clockwork`. It is on only while `APP_DEBUG=true` (or `CLOCKWORK_ENABLE=true`), and an enabled Clockwork stops the application from starting when `APP_ENV` is `production`, unless you also set `CLOCKWORK_ALLOW_PRODUCTION=true`. Outside `APP_ENV=local` and `testing`, it also refuses to start without `CLOCKWORK_AUTHENTICATION`.

## Installation

```shell
go get github.com/momotombodevs/laravel-go/clockwork
```

Add the package to `Packages` in `bootstrap/app.go`, and its query listener to `QueryListener`:

```go
package bootstrap

import (
	"github.com/momotombodevs/laravel-go/clockwork"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages:      []laravel.Package{clockwork.New()},
		QueryListener: clockwork.RecordQuery,
		// ...
	}
}
```

A package can add middleware, routes and a log handler, but not a query listener, so the `QueryListener` line is yours to add. Without it, everything but the Database tab still works. If your application already has a listener, call `RecordQuery` from it:

```go
QueryListener: func(ctx context.Context, q db.ExecutedQuery) {
	clockwork.RecordQuery(ctx, q)
	// Your own listener...
},
```

Then run your application with `APP_DEBUG=true`, open the browser's developer tools, and pick the Clockwork tab. Each page load and API call appears in its list.

## What it records

| Clockwork tab | What you see |
| --- | --- |
| Request | Method, URL without its query string, status, duration, and request headers, with secret ones redacted. |
| Database | Each query's SQL with its placeholders, duration, connection, and the file and line that ran it. |
| Log | Every record logged with the request's context at `debug` level or above, whatever `LOG_LEVEL` says, with its fields. |
| Timeline | The request's total execution time. |

Requests to `/__clockwork` itself, `OPTIONS` requests, and requests under the paths in `CLOCKWORK_EXCEPT` are not recorded. Concurrent requests keep their own queries and log entries.

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `CLOCKWORK_ENABLE` | the value of `APP_DEBUG` | Whether requests are recorded and served. While it's false, the package adds nothing: no middleware, no log handler, and `/__clockwork` answers `404`. |
| `CLOCKWORK_ALLOW_PRODUCTION` | `false` | Whether an enabled Clockwork may run while `APP_ENV` is `production`. While false, the application refuses to start there with Clockwork on. |
| `CLOCKWORK_AUTHENTICATION` | unset | A password the extension asks for before it shows recorded requests. Required unless `APP_ENV` is `local` or `testing`; there, unset leaves the endpoints open. |
| `CLOCKWORK_STORAGE_LIMIT` | `100` | How many requests are kept in memory. Recording one more drops the oldest. At least `1`. |
| `CLOCKWORK_MAX_ENTRIES` | `500` | How many queries, and how many log entries, one request keeps. At least `1`. |
| `CLOCKWORK_REDACT_HEADERS` | unset | More request headers to store as `[redacted]`, comma-separated, such as `X-Customer-Email`. |
| `CLOCKWORK_EXCEPT` | `/vendor/,/build/,/favicon.ico,/robots.txt` | Path prefixes whose requests are not recorded, comma-separated. Setting it replaces the default list. |

A limit below `1`, or a value that doesn't parse, stops the application from starting with an error that names the variable.

To change a setting in code, pass a function to `New`. It runs after the package reads the environment:

```go
Packages: []laravel.Package{
	clockwork.New(func(cfg *clockwork.Config) {
		cfg.Enable = false
	}),
},
```

## Usage

Nothing in your handlers changes. Log with the request as the context, as Laravel's [logging guide](https://laravel.com/go/docs/logging) recommends, and query through the request too, so each line and query lands in that request's recording:

```go
package orders

import (
	"log/slog"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}

	order, err := db.SelectOne[Order](r, "select * from orders where id = ?", id)
	if err != nil {
		return web.Fail(err)
	}

	slog.InfoContext(r, "Order shown.", "order", order.ID)

	return web.JSON(order)
}
```

The Log tab shows `Order shown.` with its `order` field, and the Database tab shows the query's SQL with a placeholder where the id went, never the id itself. A line logged without the request's context (`slog.Info`) isn't tied to any request, so it doesn't appear. Laravel's own `debug` lines written with the request's context, such as `cache missed`, appear in the Log tab too, except its line for each query, which the Database tab already shows, and the previews that the `log` mailer and `log` SMS sender write (`mail logged`, `mail logged html`, `SMS logged`, `SMS logged text`), which hold whole messages such as password reset links.

## Security

- **Off by default outside debug mode.** With `APP_DEBUG=false` and no `CLOCKWORK_ENABLE`, nothing is recorded, responses carry no Clockwork headers, and the `/__clockwork` routes don't exist.
- **Refuses to start in production.** When `APP_ENV` is `production`, which is Laravel's default when `APP_ENV` is unset, an enabled Clockwork returns an error from `Register`, so the application doesn't start. Only `CLOCKWORK_ALLOW_PRODUCTION=true` overrides this. A production application with Clockwork off starts as usual.
- **A password outside local and testing.** When `APP_ENV` is anything but `local` or `testing` (such as `staging`), an enabled Clockwork without `CLOCKWORK_AUTHENTICATION` returns an error from `Register` that names the variable, so the application doesn't start. This applies on top of the production rule, so production needs both `CLOCKWORK_ALLOW_PRODUCTION=true` and a password.
- **How the password works.** With `CLOCKWORK_AUTHENTICATION` set, every `/__clockwork` endpoint answers `403` with `{"requires": ["password"]}` until the extension logs in. The extension posts the password to `/__clockwork/auth` (limited to 10 attempts a minute) and sends the token it receives in `X-Clockwork-Auth`. The token is an HMAC of the password under `APP_KEY`: it doesn't contain the password, and it stays valid until either changes. Without a password, `POST /__clockwork/auth` answers `404`.
- **Secrets stay out.** Request bodies, query strings and query bindings are never recorded. A header whose value is a URL or a path, such as `Referer`, `X-Original-URL` or `X-Forwarded-Uri`, is stored without its query string and fragment. The `log` mailer's and `log` SMS sender's previews never reach the Log tab. The values of `Authorization`, `Proxy-Authorization`, `Cookie`, `Set-Cookie`, `X-CSRF-Token` and `X-XSRF-Token`, of any header whose name contains `auth`, `token`, `secret`, `password`, `key`, `session`, `csrf`, `xsrf` or `signature`, and of the headers in `CLOCKWORK_REDACT_HEADERS` are stored as `[redacted]`. Log entries are stored as your application wrote them, so don't log secrets.
- **Unguessable ids.** Each request's id is its start time in milliseconds followed by 26 random characters from the operating system's secure generator. An id in any other shape answers `404` before it is looked up. `/__clockwork/latest` and `/__clockwork/previous` still list recent ids to anyone who can reach the application, so set `CLOCKWORK_AUTHENTICATION` on any machine others can reach.
- **Bounded memory.** At most `CLOCKWORK_STORAGE_LIMIT` requests, and `CLOCKWORK_MAX_ENTRIES` queries and log entries per request, are kept, and each text is cut at 10,000 characters.

## Protocol

This package speaks the protocol of Clockwork **5.3.5**, as written by `itsgoingd/clockwork` and read by the browser extension. Recorded responses carry `X-Clockwork-Id`, `X-Clockwork-Version: 5.3.5` and `X-Clockwork-Path: /__clockwork/`.

| Endpoint | Returns |
| --- | --- |
| `GET /__clockwork/{id}` | One request, or `404`. |
| `GET /__clockwork/{id}/extended` | The same request; this package records no extended data. |
| `GET /__clockwork/latest` | The newest request, or `404`. |
| `GET /__clockwork/{id}/next/{count?}` | Up to `count` requests (10 by default, at most 100) that started after `id`, oldest first. |
| `GET /__clockwork/{id}/previous/{count?}` | Up to `count` requests that started before `id`, oldest first. |
| `POST /__clockwork/auth` | With `CLOCKWORK_AUTHENTICATION` set: `{"token": ...}` for the right `password`, otherwise `403` with `{"message": ..., "requires": ["password"]}`. |

## Differences from the PHP package

- **Memory, not files.** Requests live in memory, so a restart clears them and there is no `clockwork:clean` command. Each server process keeps its own requests.
- **No web UI.** There is no `/clockwork` page; use the browser extension.
- **Only HTTP requests.** Console commands, queued jobs and tests are not recorded.
- **Less data.** No cache, Redis, events, views, mail, notifications, middleware list, controller, session, authenticated user, memory usage, stack traces, client metrics, toolbar or `Server-Timing` header.
- **Fewer secrets.** Request bodies (`postData`), query strings (`getData`), cookies and query bindings are never recorded.
- **Production is an error.** The PHP package stays quiet when debug mode is off; this one also refuses to start an enabled Clockwork in production.
- **A queries line in `bootstrap/app.go`.** Laravel Go packages can't listen to queries, so `QueryListener: clockwork.RecordQuery` is added by hand.

## Testing

```shell
go test ./...
```

## License

The MIT License (MIT). See [LICENSE.md](LICENSE.md) for more information.
