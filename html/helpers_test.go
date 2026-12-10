package html_test

import (
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/momotombodevs/laravel-go/html"
)

var views = fstest.MapFS{
	"posts/create.html": {Data: []byte(`<meta name="csrf-token" content="{{csrfToken}}">
{{$form := htmlForm "POST" "/posts"}}
{{$form.Open}}
{{(($form.Text "title").Placeholder "Title").Render}}
{{($form.Select "status" .Statuses).Render}}
{{(($form.Hidden "published").Value 0).Render}}
{{($form.Checkbox "published").Render}}
{{range .Tags}}{{(($form.Checkbox "tags[]").Value .).Render}}{{end}}
{{($form.Text "nickname" "anonymous").Render}}
{{$form.Close}}`)},

	"posts/edit.html": {Data: []byte(`<meta name="csrf-token" content="{{csrfToken}}">
{{$form := (htmlForm "PUT" (print "/posts/" .Post.ID)).Model .Post}}
{{$form.Open}}
{{($form.Text "title").Render}}
{{($form.Select "status" .Statuses).Render}}
{{(($form.Hidden "published").Value 0).Render}}
{{($form.Checkbox "published").Render}}
{{range .Tags}}{{(($form.Checkbox "tags[]").Value .).Render}}{{end}}
{{($form.Date "publish_on").Render}}
{{($form.Password "password").Render}}
{{($form.Text "address[city]").Render}}
{{($form.Textarea "body").Render}}
{{($form.Text "subtitle" "No subtitle").Render}}
{{$form.Close}}`)},

	"avatar.html": {Data: []byte(`<meta name="csrf-token" content="{{csrfToken}}">
{{$form := ((htmlForm "patch" "/avatar").AcceptsFiles).Class "stack"}}{{$form.Open}}{{($form.File "avatar").Render}}{{$form.Close}}
{{(htmlForm "post").Open}}`)},

	"two-actions.html": {Data: []byte(`{{(htmlForm "POST" "/a" "/b").Open}}`)},

	"hostile.html": {Data: []byte(`{{(htmlForm "POST" .).Open}}`)},

	"search.html": {Data: []byte(`{{$form := htmlForm "GET" "/search"}}{{$form.Open}}{{(($form.Text "q").Attributes (dict "autocomplete" "off")).Required.Render}}{{$form.Close}}`)},

	"account.html": {Data: []byte(`{{$login := (htmlForm "POST" "/login").Bag "login"}}
{{$login.Open}}{{(($login.Email "email").ID "login-email").Render}}{{$login.Close}}
{{$register := htmlForm "POST" "/register"}}
{{$register.Open}}{{(($register.Email "email").ID "register-email").Render}}{{$register.Close}}`)},
}

type address struct {
	City string `json:"city"`
}

type post struct {
	ID        int64
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	Published bool      `json:"published"`
	Tags      []string  `json:"tags"`
	PublishOn time.Time `json:"publish_on"`
	Password  string    `json:"password"`
	Address   address   `json:"address"`
	Content   string    `form:"body" json:"content"`
}

var statuses = []html.Option{
	{Value: "draft", Label: "Draft"},
	{Value: "published", Label: "Published"},
}

var tags = []string{"go", "php", "rust"}

func editedPost() post {
	return post{
		ID:        1,
		Title:     "Hello world",
		Status:    "published",
		Published: true,
		Tags:      []string{"go", "rust"},
		PublishOn: time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC),
		Password:  "secret-hash",
		Address:   address{City: "León"},
		Content:   "A body",
	}
}

type storePost struct {
	Title     string   `json:"title"`
	Status    string   `json:"status"`
	Published bool     `json:"published"`
	Tags      []string `json:"tags"`
}

func (f *storePost) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Min(5)),
		rule.Field(&f.Status, rule.Required),
	)
}

type login struct {
	Email string `json:"email"`
}

func (f *login) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required))
}

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/posts/create", func(_ *web.Request) *web.Response {
		return web.View("posts.create", map[string]any{"Statuses": statuses, "Tags": tags})
	})
	route.Post("/posts", func(r *web.Request) *web.Response {
		if _, err := r.Validate[storePost](); err != nil {
			return web.Fail(err)
		}

		return web.Text("stored")
	})
	route.Get("/posts/1/edit", func(_ *web.Request) *web.Response {
		return web.View("posts.edit", map[string]any{"Post": editedPost(), "Statuses": statuses, "Tags": tags})
	})
	route.Put("/posts/1", func(r *web.Request) *web.Response {
		if _, err := r.Validate[storePost](); err != nil {
			return web.Fail(err)
		}

		return web.Text("updated")
	})
	route.Get("/avatar", func(_ *web.Request) *web.Response {
		return web.View("avatar", nil)
	})
	route.Get("/two-actions", func(_ *web.Request) *web.Response {
		return web.View("two-actions", nil)
	})
	route.Get("/hostile-view", func(r *web.Request) *web.Response {
		return web.View("hostile", r.URL.Query().Get("to"))
	})
	route.Get("/hostile-handler", func(r *web.Request) *web.Response {
		return web.HTML(string(html.NewForm(r, "POST", r.URL.Query().Get("to")).Open()))
	})
	route.Get("/search", func(_ *web.Request) *web.Response {
		return web.View("search", nil)
	})
	route.Get("/account", func(_ *web.Request) *web.Response {
		return web.View("account", nil)
	})
	route.Post("/login", func(r *web.Request) *web.Response {
		if _, err := r.ValidateIn[login]("login"); err != nil {
			return web.Fail(err)
		}

		return web.Text("logged in")
	})
	route.Get("/handler-form", func(r *web.Request) *web.Response {
		form := html.NewForm(r, "DELETE", "/posts/1").Model(map[string]any{"title": "From the model"})

		return web.HTML(string(form.Open() + form.Label("title", "Title").Render() + form.Text("title").Render() + form.Submit("Delete").Render() + form.Close()))
	})
}

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{html.New()},
		Views:    views,
		Routes:   laravel.Routes{Web: routes},
	}, with...)
}

var csrfMeta = regexp.MustCompile(`<meta name="csrf-token" content="([^"]+)">`)

func csrfTokenIn(t *testing.T, body string) string {
	t.Helper()

	match := csrfMeta.FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("the page has no csrf-token meta tag:\n%s", body)
	}

	return match[1]
}

func assertContains(t *testing.T, body string, want ...string) {
	t.Helper()

	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("the page doesn't contain\n%s\n\npage:\n%s", w, body)
		}
	}
}

func assertNotContains(t *testing.T, body string, unwanted ...string) {
	t.Helper()

	for _, u := range unwanted {
		if strings.Contains(body, u) {
			t.Errorf("the page contains\n%s\n\npage:\n%s", u, body)
		}
	}
}
