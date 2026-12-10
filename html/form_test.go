package html_test

import (
	"net/url"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/momotombodevs/laravel-go/html"
)

func TestAFormAddsTheCSRFTokenAndTheSpoofedMethod(t *testing.T) {
	client := newApp(t)

	body := client.Get("/posts/1/edit").AssertOK().Body

	token := csrfTokenIn(t, body)
	assertContains(t, body, `<form method="POST" action="/posts/1">`+
		`<input type="hidden" name="_method" value="PUT">`+
		`<input type="hidden" name="_token" value="`+token+`" autocomplete="off">`)
}

func TestAPostFormHasTheTokenAndNoMethodField(t *testing.T) {
	client := newApp(t)

	body := client.Get("/posts/create").AssertOK().Body

	assertContains(t, body, `<form method="POST" action="/posts"><input type="hidden" name="_token" value="`+csrfTokenIn(t, body)+`" autocomplete="off">`)
	assertNotContains(t, body, `name="_method"`)
}

func TestAGetFormHasNoTokenAndNoMethodField(t *testing.T) {
	client := newApp(t)

	client.Get("/search").AssertOK().
		AssertSeeHTML(`<form method="GET" action="/search"><input type="text" name="q" id="q" autocomplete="off" required></form>`)
}

func TestTheMethodFieldReachesTheRoute(t *testing.T) {
	client := newApp(t)

	client.Post("/posts/1", url.Values{"_method": {"PUT"}, "title": {"Hello again"}, "status": {"draft"}}).
		AssertOK().
		AssertSee("updated")
}

func TestAFailedSubmissionRefillsTheFormAndMarksTheInvalidField(t *testing.T) {
	client := newApp(t)

	res := client.From("/posts/create").Post("/posts", url.Values{
		"title":     {"Hi"},
		"status":    {"published"},
		"published": {"0", "1"},
		"tags[]":    {"go", "php"},
	}).AssertRedirect("/posts/create").AssertOK()

	assertContains(t, res.Body,
		`<input class="is-invalid" type="text" name="title" id="title" value="Hi" aria-invalid="true" placeholder="Title">`,
		`<select name="status" id="status"><option value="draft">Draft</option><option value="published" selected>Published</option></select>`,
		`<input type="checkbox" name="published" id="published" value="1" checked>`,
		`<input type="checkbox" name="tags[]" value="go" checked>`,
		`<input type="checkbox" name="tags[]" value="php" checked>`,
		`<input type="checkbox" name="tags[]" value="rust">`,
	)
}

func TestAnUncheckedBoxStaysUncheckedAfterAFailedSubmission(t *testing.T) {
	client := newApp(t)

	res := client.From("/posts/1/edit").Post("/posts/1", url.Values{
		"_method":   {"PUT"},
		"title":     {"Hi"},
		"status":    {"draft"},
		"published": {"0"},
	}).AssertRedirect("/posts/1/edit").AssertOK()

	assertContains(t, res.Body,
		`<input type="hidden" name="published" value="0">`,
		`<input type="checkbox" name="published" id="published" value="1">`,
		`<input class="is-invalid" type="text" name="title" id="title" value="Hi" aria-invalid="true">`,
		`<option value="draft" selected>Draft</option>`,
	)
}

func TestAFieldTheUserEmptiedStaysEmpty(t *testing.T) {
	client := newApp(t)

	client.From("/posts/1/edit").Post("/posts/1", url.Values{"_method": {"PUT"}, "title": {""}, "status": {"draft"}}).
		AssertRedirect("/posts/1/edit").
		AssertSeeHTML(`<input class="is-invalid" type="text" name="title" id="title" aria-invalid="true">`).
		AssertDontSee("Hello world")
}

func TestOldInputIsEscaped(t *testing.T) {
	client := newApp(t)

	res := client.From("/posts/create").Post("/posts", url.Values{
		"title": {`"><script>alert(1)</script>`},
	}).AssertRedirect("/posts/create").AssertOK()

	assertContains(t, res.Body, `<input type="text" name="title" id="title" value="&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;" placeholder="Title">`)
	assertNotContains(t, res.Body, `<script>alert(1)</script>`)
}

func TestTheModelFillsTheFields(t *testing.T) {
	client := newApp(t)

	body := client.Get("/posts/1/edit").AssertOK().Body

	assertContains(t, body,
		`<input type="text" name="title" id="title" value="Hello world">`,
		`<option value="published" selected>Published</option>`,
		`<input type="checkbox" name="published" id="published" value="1" checked>`,
		`<input type="checkbox" name="tags[]" value="go" checked>`,
		`<input type="checkbox" name="tags[]" value="php">`,
		`<input type="checkbox" name="tags[]" value="rust" checked>`,
		`<input type="date" name="publish_on" id="publish_on" value="2026-03-04">`,
		`<input type="text" name="address[city]" id="address[city]" value="León">`,
		`<textarea name="body" id="body">A body</textarea>`,
		`<input type="text" name="subtitle" id="subtitle" value="No subtitle">`,
	)
}

func TestAPasswordFieldNeverShowsTheModelsPassword(t *testing.T) {
	client := newApp(t)

	client.Get("/posts/1/edit").AssertOK().
		AssertSeeHTML(`<input type="password" name="password" id="password">`).
		AssertDontSee("secret-hash")
}

func TestAFieldWithoutOldInputOrModelShowsItsDefault(t *testing.T) {
	client := newApp(t)

	client.Get("/posts/create").AssertOK().
		AssertSeeHTML(`<input type="text" name="nickname" id="nickname" value="anonymous">`)
}

func TestAFormMarksOnlyTheErrorsOfItsBag(t *testing.T) {
	client := newApp(t)

	res := client.From("/account").Post("/login", url.Values{}).AssertRedirect("/account").AssertOK()

	assertContains(t, res.Body,
		`<input class="is-invalid" type="email" name="email" id="login-email" aria-invalid="true">`,
		`<input type="email" name="email" id="register-email">`,
	)
}

func TestTheErrorClassComesFromTheEnvironment(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"HTML_ERROR_CLASS": "border-red-500 ring-1"}))

	client.From("/posts/create").Post("/posts", url.Values{"status": {"draft"}}).AssertOK().
		AssertSeeHTML(`<input class="border-red-500 ring-1" type="text" name="title" id="title" aria-invalid="true" placeholder="Title">`)
}

func TestAnEmptyErrorClassLeavesOnlyAriaInvalid(t *testing.T) {
	client := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Packages = []laravel.Package{html.New(func(cfg *html.Config) { cfg.ErrorClass = "" })}
	}))

	client.From("/posts/create").Post("/posts", url.Values{"status": {"draft"}}).AssertOK().
		AssertSeeHTML(`<input type="text" name="title" id="title" aria-invalid="true" placeholder="Title">`)
}

func TestTheErrorClassMayBeSetInCode(t *testing.T) {
	client := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Packages = []laravel.Package{html.New(func(cfg *html.Config) { cfg.ErrorClass = "error" })}
	}))

	client.From("/posts/create").Post("/posts", url.Values{"status": {"draft"}}).AssertOK().
		AssertSeeHTML(`<input class="error" type="text" name="title" id="title" aria-invalid="true" placeholder="Title">`)
}

func TestAHandlerBuildsAFormForTheRequest(t *testing.T) {
	client := newApp(t)

	token := csrfTokenIn(t, client.Get("/posts/create").Body)

	client.Get("/handler-form").AssertOK().AssertSeeHTML(`<form method="POST" action="/posts/1">` +
		`<input type="hidden" name="_method" value="DELETE">` +
		`<input type="hidden" name="_token" value="` + token + `" autocomplete="off">` +
		`<label for="title">Title</label>` +
		`<input type="text" name="title" id="title" value="From the model">` +
		`<button type="submit">Delete</button>` +
		`</form>`)
}

func TestAHandlersFormShowsOldInputAndErrors(t *testing.T) {
	client := newApp(t)

	client.From("/handler-form").Post("/posts", url.Values{"title": {"Hi"}}).
		AssertRedirect("/handler-form").
		AssertSeeHTML(`<input class="is-invalid" type="text" name="title" id="title" value="Hi" aria-invalid="true">`)
}

func TestTheZeroFormTakesValuesFromItsModelAndDefaults(t *testing.T) {
	form := html.Form{}.Model(map[string]any{"name": "Ada", "admin": true})

	tests := []struct {
		name    string
		element html.Element
		want    string
	}{
		{"model value", form.Text("name"), `<input type="text" name="name" id="name" value="Ada">`},
		{"default", form.Email("email", "ada@example.com"), `<input type="email" name="email" id="email" value="ada@example.com">`},
		{"checkbox from a bool", form.Checkbox("admin"), `<input type="checkbox" name="admin" id="admin" value="1" checked>`},
		{"select from the default", form.Select("role", []html.Option{{Value: 1, Label: "User"}, {Value: 2, Label: "Admin"}}, 2), `<select name="role" id="role"><option value="1">User</option><option value="2" selected>Admin</option></select>`},
		{"radio from the default", form.Radio("plan", "pro", "pro"), `<input type="radio" name="plan" id="plan_pro" value="pro" checked>`},
		{"explicit value wins", form.Text("name").Value("Grace"), `<input type="text" name="name" id="name" value="Grace">`},
		{"explicit checked wins", form.Checkbox("admin").Checked(false), `<input type="checkbox" name="admin" id="admin" value="1">`},
		{"model wins over the default", form.Text("name", "Default"), `<input type="text" name="name" id="name" value="Ada">`},
		{"pointer to a struct", html.Form{}.Model(&address{City: "Granada"}).Text("city"), `<input type="text" name="city" id="city" value="Granada">`},
		{"struct field by its name", html.Form{}.Model(struct{ Nickname string }{"Ace"}).Text("nickname"), `<input type="text" name="nickname" id="nickname" value="Ace">`},
		{"nil pointer model", html.Form{}.Model((*address)(nil)).Text("city", "Managua"), `<input type="text" name="city" id="city" value="Managua">`},
		{"list item", html.Form{}.Model(map[string]any{"items": []map[string]int{{"qty": 3}}}).Number("items[0][qty]"), `<input type="number" name="items[0][qty]" id="items[0][qty]" value="3">`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.element.Render()); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}

	if got := form.Open() + form.Close(); got != "" {
		t.Errorf("the zero form rendered %q, want nothing", got)
	}
}

func TestAFormAcceptsFilesAndCustomAttributes(t *testing.T) {
	client := newApp(t)

	body := client.Get("/avatar").AssertOK().Body

	assertContains(t, body, `<form class="stack" method="POST" action="/avatar" enctype="multipart/form-data">`+
		`<input type="hidden" name="_method" value="PATCH">`+
		`<input type="hidden" name="_token" value="`+csrfTokenIn(t, body)+`" autocomplete="off">`+
		`<input type="file" name="avatar" id="avatar">`+
		`</form>`)
}

func TestAFormWithoutAnActionPostsToItsPage(t *testing.T) {
	client := newApp(t)

	client.Get("/avatar").AssertOK().AssertSeeHTML(`<form method="POST"><input type="hidden" name="_token"`)
}

func TestHtmlFormRejectsASecondAction(t *testing.T) {
	client := newApp(t)

	client.Get("/two-actions").AssertInternalServerError()
}
