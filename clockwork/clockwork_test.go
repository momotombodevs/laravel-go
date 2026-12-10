package clockwork_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/momotombodevs/laravel-go/clockwork"
)

func TestADebugRequestCarriesTheHeadersTheExtensionReads(t *testing.T) {
	client := newApp(t)

	res := client.Get("/users").
		AssertOK().
		AssertHeader("X-Clockwork-Version", "5.3.5").
		AssertHeader("X-Clockwork-Path", "/__clockwork/")

	if id := clockworkID(t, res); !strings.Contains(id, "-") {
		t.Fatalf("got id %q, want <milliseconds>-<random>", id)
	}
}

func TestNothingIsRecordedWhileClockworkIsOff(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"debug off":              {"APP_DEBUG": "false"},
		"CLOCKWORK_ENABLE false": {"APP_DEBUG": "true", "CLOCKWORK_ENABLE": "false"},
		"configured off in New":  {"APP_DEBUG": "true", "CLOCKWORK_ENABLE": "true"},
	} {
		t.Run(name, func(t *testing.T) {
			options := []laraveltest.Option{laraveltest.Env(vars)}
			if name == "configured off in New" {
				options = append(options, laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
					o.Packages = []laravel.Package{clockwork.New(func(cfg *clockwork.Config) { cfg.Enable = false })}
				}))
			}
			client := newApp(t, options...)

			client.Get("/users").
				AssertHeaderMissing("X-Clockwork-Id").
				AssertHeaderMissing("X-Clockwork-Version")
			client.Get("/__clockwork/latest").AssertNotFound()
		})
	}
}

func TestClockworkEnableRecordsWithoutDebugMode(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"APP_DEBUG": "false", "CLOCKWORK_ENABLE": "true"}))

	id := clockworkID(t, client.Get("/users"))

	if got := recorded(t, client, id)["uri"]; got != "/users" {
		t.Fatalf("got uri %v, want /users", got)
	}
}

func TestTheExtensionReadsARequestByItsID(t *testing.T) {
	client := newApp(t)
	id := clockworkID(t, client.Get("/users?page=2"))

	request := recorded(t, client, id)

	want := map[string]any{
		"id":             id,
		"version":        float64(1),
		"type":           "request",
		"method":         "GET",
		"uri":            "/users",
		"responseStatus": float64(200),
	}
	for key, value := range want {
		if request[key] != value {
			t.Errorf("%s: got %v, want %v", key, request[key], value)
		}
	}
	if url, _ := request["url"].(string); !strings.HasSuffix(url, "/users") {
		t.Errorf("url: got %q, want it to end with /users and leave out the query string", url)
	}
	if duration, _ := request["responseDuration"].(float64); duration < 0 {
		t.Errorf("responseDuration: got %v, want at least 0", duration)
	}
	if start, _ := request["time"].(float64); start < 1_000_000_000 {
		t.Errorf("time: got %v, want seconds since 1970", start)
	}
	for _, list := range []string{"databaseQueries", "log", "cacheQueries", "events", "middleware", "userData", "timelineData"} {
		if _, ok := request[list].([]any); !ok {
			t.Errorf("%s: got %T, want an array", list, request[list])
		}
	}
	client.Get("/__clockwork/"+id).AssertJSONPath("timelineData.0.description", "Total execution time")
	client.Get("/__clockwork/"+id+"/extended").AssertOK().AssertJSONPath("id", id)
	client.Get("/__clockwork/latest").AssertOK().AssertJSONPath("id", id)
}

func TestTheExtensionsOwnRequestsAndAssetsAreNotRecorded(t *testing.T) {
	client := newApp(t)
	id := clockworkID(t, client.Get("/users"))

	client.Get("/__clockwork/" + id).AssertOK().AssertHeaderMissing("X-Clockwork-Id")
	client.Get("/__clockwork/latest").AssertOK().AssertHeaderMissing("X-Clockwork-Id")
	for _, path := range []string{"/build/assets/app.js", "/vendor/inspire/inspire.css", "/favicon.ico"} {
		client.Get(path).AssertHeaderMissing("X-Clockwork-Id")
	}
	client.Do(httptest.NewRequest(http.MethodOptions, "/users", nil)).AssertHeaderMissing("X-Clockwork-Id")
	client.Get("/__clockwork/latest").AssertJSONPath("id", id)
}

func TestClockworkExceptReplacesTheIgnoredPaths(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CLOCKWORK_EXCEPT": "/users"}))

	client.Get("/users").AssertOK().AssertHeaderMissing("X-Clockwork-Id")
	clockworkID(t, client.Get("/build/assets/app.js"))
}

func TestSecretHeadersAreRedacted(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CLOCKWORK_REDACT_HEADERS": "X-Customer-Email"}))

	res := client.
		WithHeader("Authorization", "Bearer super-secret-token").
		WithHeader("Proxy-Authorization", "Basic super-secret-proxy").
		WithHeader("X-Webhook-Signature", "super-secret-signature").
		WithHeader("Cookie", "laravel_session=super-secret-session").
		WithHeader("X-Api-Key", "super-secret-key").
		WithHeader("X-CSRF-Token", "super-secret-csrf").
		WithHeader("X-XSRF-Token", "super-secret-xsrf").
		WithHeader("X-Customer-Email", "super-secret@example.com").
		WithHeader("Accept-Language", "es").
		Get("/users")
	id := clockworkID(t, res)

	stored := client.Get("/__clockwork/" + id).AssertOK()
	for _, name := range []string{"authorization", "proxy-authorization", "x-webhook-signature", "cookie", "x-api-key", "x-csrf-token", "x-xsrf-token", "x-customer-email"} {
		stored.AssertJSONPath("headers."+name, []any{"[redacted]"})
	}
	stored.AssertJSONPath("headers.accept-language", []any{"es"}).AssertDontSee("super-secret")
}

func TestRequestBodiesAndQueryStringsAreNotRecorded(t *testing.T) {
	client := newApp(t)

	res := client.Post("/api/orders?token=super-secret-query", url.Values{
		"email":    {"taylor@example.com"},
		"password": {"super-secret-password"},
	})
	id := clockworkID(t, res.AssertNoContent())

	client.Get("/__clockwork/"+id).
		AssertOK().
		AssertJSONPath("method", "POST").
		AssertJSONPath("uri", "/api/orders").
		AssertJSONPath("responseStatus", 204).
		AssertDontSee("super-secret").
		AssertDontSee("taylor@example.com")
}

func TestLogEntriesWrittenInTheHandlerAppearWhateverTheLogLevel(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"LOG_LEVEL": "warning"}))
	id := clockworkID(t, client.Get("/log"))

	client.Get("/__clockwork/"+id).
		AssertOK().
		AssertJSONCount("log", 3).
		AssertJSONFragment(map[string]any{"message": "Order shipped", "level": "info", "context": map[string]any{"order": 7}}).
		AssertJSONFragment(map[string]any{"message": "Stock is low", "level": "warning"}).
		AssertJSONFragment(map[string]any{"message": "Cache warmed", "level": "debug", "context": map[string]any{"cache": map[string]any{"keys": 3}}}).
		AssertJSONMissing(map[string]any{"message": "Logged without the request"})

	request := recorded(t, client, id)
	start := request["time"].(float64)
	for _, entry := range request["log"].([]any) {
		if at := entry.(map[string]any)["time"].(float64); at < start {
			t.Errorf("a log entry's time %v is before the request's %v", at, start)
		}
	}
}

func TestLongTextIsCutAtTenThousandCharacters(t *testing.T) {
	client := newApp(t)
	id := clockworkID(t, client.Get("/log/long"))

	message := client.Get("/__clockwork/" + id).JSON[struct {
		Log []struct {
			Message string `json:"message"`
		} `json:"log"`
	}]().Log[0].Message

	if !strings.HasSuffix(message, "…") || utf8.RuneCountInString(message) != 10_001 {
		t.Fatalf("got a message of %d characters, want 10,000 and an ellipsis", utf8.RuneCountInString(message))
	}
}

func TestLaravelsOwnDebugLinesAppearInTheLog(t *testing.T) {
	client := newApp(t)
	id := clockworkID(t, client.Get("/cache").AssertOK())

	client.Get("/__clockwork/" + id).AssertJSONFragment(map[string]any{"message": "cache missed", "level": "debug"})
}

func TestMaxEntriesLimitsEachRequestsLog(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CLOCKWORK_MAX_ENTRIES": "2"}))
	id := clockworkID(t, client.Get("/log"))

	client.Get("/__clockwork/"+id).AssertJSONCount("log", 2)
}

func TestQueriesAppearWithTheirSQLAndWhereTheyRan(t *testing.T) {
	client := newApp(t)
	id := clockworkID(t, client.Get("/query").AssertOK())

	request := recorded(t, client, id)

	queries := request["databaseQueries"].([]any)
	i := slices.IndexFunc(queries, func(q any) bool { return q.(map[string]any)["query"] == "select ? + 1" })
	if i < 0 {
		t.Fatalf("the query was not recorded: %v", queries)
	}
	query := queries[i].(map[string]any)
	if duration := query["duration"].(float64); duration < 0 {
		t.Errorf("duration: got %v, want at least 0", duration)
	}
	if file := query["file"].(string); !strings.HasSuffix(file, "helpers_test.go") || query["line"].(float64) <= 0 {
		t.Errorf("got %v:%v, want the line in helpers_test.go that ran the query", file, query["line"])
	}
	if bindings := query["bindings"].([]any); len(bindings) != 0 {
		t.Errorf("bindings: got %v, want none", bindings)
	}
	if count := request["databaseQueriesCount"].(float64); int(count) != len(queries) {
		t.Errorf("databaseQueriesCount: got %v, want %d", count, len(queries))
	}
	if selects := request["databaseSelects"].(float64); selects < 1 {
		t.Errorf("databaseSelects: got %v, want at least 1", selects)
	}
	client.Get("/__clockwork/" + id).AssertJSONMissing(map[string]any{"message": "query"})
}

func TestConcurrentRequestsKeepTheirOwnQueriesAndLogs(t *testing.T) {
	client := newApp(t)

	ids := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, name := range []string{"first", "second"} {
		browser := client.NewBrowser()
		wg.Go(func() {
			id := browser.Get("/slow/" + name).Header.Get("X-Clockwork-Id")
			mu.Lock()
			ids[name] = id
			mu.Unlock()
		})
	}
	wg.Wait()

	for own, other := range map[string]string{"first": "second", "second": "first"} {
		stored := client.Get("/__clockwork/" + ids[own]).AssertOK()
		stored.AssertJSONCount("log", 2).
			AssertJSONPath("log.0.message", own+" started").
			AssertJSONPath("log.1.message", own+" finished").
			AssertSee("select '" + own + "'").
			AssertDontSee("select '" + other + "'")
	}
}

func TestTheExtensionWalksToTheNextAndPreviousRequests(t *testing.T) {
	client := newApp(t)
	var ids []string
	for range 3 {
		ids = append(ids, clockworkID(t, client.Get("/users")))
		client.Travel(time.Second)
	}

	for uri, want := range map[string][]string{
		"/__clockwork/" + ids[0] + "/next":       ids[1:],
		"/__clockwork/" + ids[0] + "/next/1":     ids[1:2],
		"/__clockwork/" + ids[2] + "/previous":   ids[:2],
		"/__clockwork/" + ids[2] + "/previous/1": ids[1:2],
		"/__clockwork/" + ids[2] + "/next":       nil,
	} {
		if got := idsOf(t, client.Get(uri)); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", uri, got, want)
		}
	}
	client.Get("/__clockwork/latest").AssertJSONPath("id", ids[2])
}

func TestStorageKeepsOnlyTheNewestRequests(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CLOCKWORK_STORAGE_LIMIT": "2"}))
	var ids []string
	for range 3 {
		ids = append(ids, clockworkID(t, client.Get("/users")))
		client.Travel(time.Second)
	}

	client.Get("/__clockwork/" + ids[0]).AssertNotFound()
	recorded(t, client, ids[1])
	recorded(t, client, ids[2])
	if got := idsOf(t, client.Get("/__clockwork/"+ids[2]+"/previous/100")); !slices.Equal(got, ids[1:2]) {
		t.Fatalf("got %v, want only %v before the newest", got, ids[1:2])
	}
}

func TestUnknownAndMalformedIDsAreNotFound(t *testing.T) {
	client := newApp(t)
	id := clockworkID(t, client.Get("/users"))

	for _, uri := range []string{
		"/__clockwork/1796630400000-AAAAAAAAAAAAAAAAAAAAAAAAAA",
		"/__clockwork/" + strings.ToLower(id),
		"/__clockwork/" + id + "A",
		"/__clockwork/" + id[:len(id)-1],
		"/__clockwork/" + strings.Replace(id, "-", "_", 1),
		"/__clockwork/..%2F..%2F.env",
		"/__clockwork/%2E%2E%2Fsecret",
		"/__clockwork/1796630400000-..%2F..%2F..%2Fetc%2Fpasswd",
		"/__clockwork/notes",
		"/__clockwork/..%2Fsecret/next",
		"/__clockwork/notes/next",
		"/__clockwork/latest/previous/5",
		"/__clockwork/" + id + "/previous/many",
	} {
		client.Get(uri).AssertNotFound()
	}
}

func TestIDsAreRandom(t *testing.T) {
	client := newApp(t).Freeze()

	first := clockworkID(t, client.Get("/users"))
	second := clockworkID(t, client.Get("/users"))

	if first == second {
		t.Fatalf("two requests got the same id %q", first)
	}
}

func TestProductionRefusesToStartUnlessAllowed(t *testing.T) {
	for _, tt := range []struct {
		name    string
		debug   bool
		vars    map[string]string
		wantErr bool
	}{
		{name: "debug on", debug: true, wantErr: true},
		{name: "CLOCKWORK_ENABLE on", vars: map[string]string{"CLOCKWORK_ENABLE": "true"}, wantErr: true},
		{name: "allowed, with a password", debug: true, vars: map[string]string{"CLOCKWORK_ALLOW_PRODUCTION": "true", "CLOCKWORK_AUTHENTICATION": "hunter2"}},
		{name: "debug off", debug: false},
		{name: "CLOCKWORK_ENABLE off", debug: true, vars: map[string]string{"CLOCKWORK_ENABLE": "false"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := laraveltest.Config()
			cfg.App.Env = config.Production
			cfg.App.Debug = tt.debug

			app, err := laravel.New(laravel.Options{
				Config:   cfg,
				Env:      config.NewEnv(tt.vars),
				Packages: []laravel.Package{clockwork.New()},
			})
			if err == nil {
				_ = app.Close()
			}

			if tt.wantErr != (err != nil) {
				t.Fatalf("got error %v, want an error: %v", err, tt.wantErr)
			}
			if tt.wantErr && !strings.Contains(err.Error(), "CLOCKWORK_ALLOW_PRODUCTION") {
				t.Fatalf("got %v, want an error naming CLOCKWORK_ALLOW_PRODUCTION", err)
			}
		})
	}
}

func TestAPasswordIsRequiredOutsideLocalAndTesting(t *testing.T) {
	for _, tt := range []struct {
		environment config.Environment
		vars        map[string]string
		wantErr     bool
	}{
		{environment: config.Staging, wantErr: true},
		{environment: "preview", wantErr: true},
		{environment: config.Production, vars: map[string]string{"CLOCKWORK_ALLOW_PRODUCTION": "true"}, wantErr: true},
		{environment: config.Staging, vars: map[string]string{"CLOCKWORK_AUTHENTICATION": "hunter2"}},
		{environment: config.Local},
		{environment: config.Testing},
	} {
		t.Run(fmt.Sprintf("%s %v", tt.environment, tt.vars), func(t *testing.T) {
			cfg := laraveltest.Config()
			cfg.App.Env = tt.environment
			cfg.App.Debug = true

			app, err := laravel.New(laravel.Options{
				Config:   cfg,
				Env:      config.NewEnv(tt.vars),
				Packages: []laravel.Package{clockwork.New()},
			})
			if err == nil {
				_ = app.Close()
			}

			if tt.wantErr != (err != nil) {
				t.Fatalf("got error %v, want an error: %v", err, tt.wantErr)
			}
			if tt.wantErr && !strings.Contains(err.Error(), "CLOCKWORK_AUTHENTICATION") {
				t.Fatalf("got %v, want an error naming CLOCKWORK_AUTHENTICATION", err)
			}
		})
	}
}

func TestMailAndSMSPreviewsStayOutOfTheLog(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{
		"APP_ENV":                  "staging",
		"APP_URL":                  "http://example.com",
		"CLOCKWORK_AUTHENTICATION": "hunter2",
		"MAIL_MAILER":              "log",
		"SMS_SENDER":               "log",
	}))
	token := client.PostJSON("/__clockwork/auth", map[string]string{"password": "hunter2"}).
		AssertOK().JSON[map[string]string]()["token"]
	reader := client.NewBrowser().WithHeader("X-Clockwork-Auth", token)

	for _, uri := range []string{"/forgot", "/text"} {
		id := clockworkID(t, client.Get(uri).AssertOK())

		reader.Get("/__clockwork/" + id).
			AssertOK().
			AssertDontSee("SECRETTOKEN123").
			AssertDontSee("SECRETCODE913642").
			AssertDontSee("taylor@example.com").
			AssertDontSee("+15555550123")
	}
}

func TestURLHeadersAreStoredWithoutTheirQueryString(t *testing.T) {
	client := newApp(t)

	res := client.
		WithHeader("Referer", "https://example.com/reset-password/T?email=x%40y&signature=SECRETSIGNATURE").
		WithHeader("X-Original-URL", "/reset?token=SECRETTOKEN").
		WithHeader("X-Forwarded-Uri", "/admin#SECRETFRAGMENT").
		Get("/users")
	id := clockworkID(t, res)

	client.Get("/__clockwork/"+id).
		AssertOK().
		AssertJSONPath("headers.referer", []any{"https://example.com/reset-password/T"}).
		AssertJSONPath("headers.x-original-url", []any{"/reset"}).
		AssertJSONPath("headers.x-forwarded-uri", []any{"/admin"}).
		AssertDontSee("SECRET")
}

func TestInvalidLimitsStopTheApplication(t *testing.T) {
	for _, tt := range []struct{ variable, value string }{
		{"CLOCKWORK_STORAGE_LIMIT", "0"},
		{"CLOCKWORK_MAX_ENTRIES", "0"},
		{"CLOCKWORK_STORAGE_LIMIT", "many"},
	} {
		t.Run(tt.variable+"="+tt.value, func(t *testing.T) {
			variable := tt.variable
			cfg := laraveltest.Config()
			cfg.App.Debug = true

			app, err := laravel.New(laravel.Options{
				Config:   cfg,
				Env:      config.NewEnv(map[string]string{variable: tt.value}),
				Packages: []laravel.Package{clockwork.New()},
			})
			if err == nil {
				_ = app.Close()
				t.Fatal("the application started")
			}
			if !strings.Contains(err.Error(), variable) {
				t.Fatalf("got %v, want an error naming %s", err, variable)
			}
		})
	}
}

func TestAPasswordGuardsEveryEndpoint(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CLOCKWORK_AUTHENTICATION": "hunter2"}))
	id := clockworkID(t, client.Get("/users"))

	for _, uri := range []string{
		"/__clockwork/" + id,
		"/__clockwork/" + id + "/extended",
		"/__clockwork/" + id + "/next",
		"/__clockwork/" + id + "/previous/1",
		"/__clockwork/latest",
	} {
		client.Get(uri).AssertForbidden().AssertJSONPath("requires", []any{"password"})
		client.WithHeader("X-Clockwork-Auth", "hunter2").Get(uri).AssertForbidden()
	}
}

func TestTheExtensionLogsInWithThePasswordAndReadsWithTheToken(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CLOCKWORK_AUTHENTICATION": "hunter2"}))
	id := clockworkID(t, client.Get("/users"))

	client.PostJSON("/__clockwork/auth", map[string]string{"username": "", "password": "wrong"}).
		AssertForbidden().
		AssertJSONPath("requires", []any{"password"})
	login := client.PostJSON("/__clockwork/auth", map[string]string{"username": "", "password": "hunter2"}).AssertOK()
	token := login.JSON[map[string]string]()["token"]
	if token == "" || strings.Contains(token, "hunter2") {
		t.Fatalf("got token %q, want one that doesn't hold the password", token)
	}

	client.WithHeader("X-Clockwork-Auth", token).Get("/__clockwork/"+id).AssertOK().AssertJSONPath("id", id)
}

func TestLoginAttemptsAreLimitedToTenAMinute(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"CLOCKWORK_AUTHENTICATION": "hunter2"}))

	for range 10 {
		client.PostJSON("/__clockwork/auth", map[string]string{"password": "wrong"}).AssertForbidden()
	}
	client.PostJSON("/__clockwork/auth", map[string]string{"password": "hunter2"}).AssertTooManyRequests()
}

func TestWithoutAPasswordThereIsNoLoginRoute(t *testing.T) {
	client := newApp(t)

	client.PostJSON("/__clockwork/auth", map[string]string{"password": "anything"}).AssertNotFound()
}
