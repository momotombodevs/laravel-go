package html_test

import (
	"html/template"
	"testing"

	"github.com/momotombodevs/laravel-go/html"
)

func TestElementsRender(t *testing.T) {
	countries := []html.Option{
		{Value: "", Label: "None"},
		{Value: "ni", Label: "Nicaragua", Group: "Americas"},
		{Value: "nl", Label: "Netherlands", Group: "Europe"},
		{Value: "cr", Label: "Costa Rica", Group: "Americas"},
	}

	tests := []struct {
		name    string
		element html.Element
		want    string
	}{
		{"tag with classes and id", html.Tag("section").Class("a b").Class("b c").ID("main"), `<section class="a b c" id="main"></section>`},
		{"children", html.Div(html.Span("hi"), " & more ", template.HTML("<b>bold</b>"), nil, 42), `<div><span>hi</span> &amp; more <b>bold</b>42</div>`},
		{"list of children", html.Tag("ul").Children([]html.Element{html.Tag("li").Text("a"), html.Tag("li").Text("b")}), `<ul><li>a</li><li>b</li></ul>`},
		{"link", html.A("/docs?a=1&b=2", "Docs"), `<a href="/docs?a=1&amp;b=2">Docs</a>`},
		{"link without href", html.A("", "Nowhere"), `<a>Nowhere</a>`},
		{"image is void", html.Img("/logo.png", ""), `<img src="/logo.png" alt="">`},
		{"void element drops children", html.Img("/a.png", "A").Text("ignored"), `<img src="/a.png" alt="A">`},
		{"button doesn't submit", html.Button("Open"), `<button type="button">Open</button>`},
		{"submit", html.Submit("Save"), `<button type="submit">Save</button>`},
		{"label", html.Label("email", "Email"), `<label for="email">Email</label>`},
		{"input", html.Input("tel", "phone"), `<input type="tel" name="phone" id="phone">`},
		{"text input with boolean attributes", html.Text("q").Required().Disabled().Readonly().Autofocus().Placeholder("Search"), `<input type="text" name="q" id="q" required disabled readonly autofocus placeholder="Search">`},
		{"email", html.Email("email"), `<input type="email" name="email" id="email">`},
		{"password", html.Password("password"), `<input type="password" name="password" id="password">`},
		{"number", html.Number("age").Attribute("min", 18), `<input type="number" name="age" id="age" min="18">`},
		{"date", html.Date("born"), `<input type="date" name="born" id="born">`},
		{"hidden has no id", html.Hidden("page", 2), `<input type="hidden" name="page" value="2">`},
		{"file", html.File("avatar").Attribute("accept", "image/*"), `<input type="file" name="avatar" id="avatar" accept="image/*">`},
		{"checkbox", html.Checkbox("remember").Checked(true), `<input type="checkbox" name="remember" id="remember" value="1" checked>`},
		{"unchecked checkbox", html.Checkbox("remember").Checked(false), `<input type="checkbox" name="remember" id="remember" value="1">`},
		{"checkbox in a group has no id", html.Checkbox("tags[]").Value("go"), `<input type="checkbox" name="tags[]" value="go">`},
		{"radio", html.Radio("color", "Dark Blue"), `<input type="radio" name="color" id="color_dark-blue" value="Dark Blue">`},
		{"textarea", html.Textarea("bio").Value("Line <one>"), `<textarea name="bio" id="bio">Line &lt;one&gt;</textarea>`},
		{"select with groups", html.Select("country", countries), `<select name="country" id="country"><option value="">None</option><optgroup label="Americas"><option value="ni">Nicaragua</option><option value="cr">Costa Rica</option></optgroup><optgroup label="Europe"><option value="nl">Netherlands</option></optgroup></select>`},
		{"select with a value", html.Select("country", countries).Value("cr"), `<select name="country" id="country"><option value="">None</option><optgroup label="Americas"><option value="ni">Nicaragua</option><option value="cr" selected>Costa Rica</option></optgroup><optgroup label="Europe"><option value="nl">Netherlands</option></optgroup></select>`},
		{"select with a placeholder", html.Select("size", []html.Option{{Value: "s", Label: "Small"}}).Placeholder("Pick a size"), `<select name="size" id="size"><option value="">Pick a size</option><option value="s">Small</option></select>`},
		{"multiple select", html.Select("tags", []html.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}, {Value: "c", Label: "C"}}).Multiple().Value([]string{"a", "c"}), `<select name="tags[]" id="tags" multiple><option value="a" selected>A</option><option value="b">B</option><option value="c" selected>C</option></select>`},
		{"attribute true is bare", html.Tag("details").Attribute("open", true), `<details open></details>`},
		{"attribute false removes it", html.Text("q").Required().Attribute("required", false), `<input type="text" name="q" id="q">`},
		{"attribute nil removes it", html.Text("q").Attribute("id", nil), `<input type="text" name="q">`},
		{"attribute replaces in place", html.Text("q").Attribute("type", "search"), `<input type="search" name="q" id="q">`},
		{"attribute if", html.Div().AttributeIf(true, "role", "alert").AttributeIf(false, "hidden", true), `<div role="alert"></div>`},
		{"attributes from a map", html.Div().Attributes(map[string]any{"title": "Hi", "class": "card", "aria-hidden": "true", "hidden": false}), `<div class="card" aria-hidden="true" title="Hi"></div>`},
		{"class if", html.Div().ClassIf(true, "active").ClassIf(false, "hidden"), `<div class="active"></div>`},
		{"class through attribute", html.Div().Class("a").Attribute("class", "b"), `<div class="a b"></div>`},
		{"data", html.Div().Data("id", 42), `<div data-id="42"></div>`},
		{"forget attribute", html.Text("q").Class("x").ForgetAttribute("class").ForgetAttribute("id"), `<input type="text" name="q">`},
		{"if", html.Div().If(true, func(e html.Element) html.Element { return e.Class("on") }), `<div class="on"></div>`},
		{"unless", html.Div().Unless(true, func(e html.Element) html.Element { return e.Class("on") }), `<div></div>`},
		{"text replaces children", html.Div("a", "b").Text("c"), `<div>c</div>`},
		{"trusted markup", html.Div().HTML("<em>trusted</em>"), `<div><em>trusted</em></div>`},
		{"zero element", html.Element{}, ``},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.element.Render()); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestOpenAndCloseSplitAnElement(t *testing.T) {
	div := html.Div(html.Span("first")).Class("card")

	if got, want := string(div.Open()), `<div class="card"><span>first</span>`; got != want {
		t.Errorf("Open: got %s, want %s", got, want)
	}
	if got, want := string(div.Close()), `</div>`; got != want {
		t.Errorf("Close: got %s, want %s", got, want)
	}
	if got := string(html.Img("/a.png", "A").Close()); got != "" {
		t.Errorf("Close of a void element: got %s, want nothing", got)
	}
	if got, want := div.String(), `<div class="card"><span>first</span></div>`; got != want {
		t.Errorf("String: got %s, want %s", got, want)
	}
}

func TestMethodsLeaveTheOriginalElementUnchanged(t *testing.T) {
	base := html.Div("base").Class("card").Attribute("title", "Base")

	a := base.Class("a").Children("a").Attribute("title", "A")
	b := base.Class("b").Children("b").Attribute("title", "B")

	for _, tt := range []struct {
		name    string
		element html.Element
		want    string
	}{
		{"base", base, `<div class="card" title="Base">base</div>`},
		{"a", a, `<div class="card a" title="A">basea</div>`},
		{"b", b, `<div class="card b" title="B">baseb</div>`},
	} {
		if got := string(tt.element.Render()); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}
}

func TestRenderingEscapesHostileValues(t *testing.T) {
	hostile := `"><script>alert('x')</script>`
	escaped := `&#34;&gt;&lt;script&gt;alert(&#39;x&#39;)&lt;/script&gt;`

	tests := []struct {
		name    string
		element html.Element
		want    string
	}{
		{"attribute value", html.Div().Attribute("title", hostile), `<div title="` + escaped + `"></div>`},
		{"class", html.Div().Class(hostile), `<div class="&#34;&gt;&lt;script&gt;alert(&#39;x&#39;)&lt;/script&gt;"></div>`},
		{"text", html.Span(hostile), `<span>` + escaped + `</span>`},
		{"input value", html.Text("q").Value(hostile), `<input type="text" name="q" id="q" value="` + escaped + `">`},
		{"textarea value", html.Textarea("q").Value("</textarea>" + hostile), `<textarea name="q" id="q">&lt;/textarea&gt;` + escaped + `</textarea>`},
		{"option label and value", html.Select("s", []html.Option{{Value: hostile, Label: hostile, Group: hostile}}), `<select name="s" id="s"><optgroup label="` + escaped + `"><option value="` + escaped + `">` + escaped + `</option></optgroup></select>`},
		{"link text and href", html.A(hostile, hostile), `<a href="` + escaped + `">` + escaped + `</a>`},
		{"radio id", html.Radio("c", hostile), `<input type="radio" name="c" id="c_script-alert-x-script" value="` + escaped + `">`},
		{"attribute name with a quote", html.Div().Attribute(`x"onclick`, "alert(1)"), `<div></div>`},
		{"attribute name with a space", html.Div().Attribute("a onclick", "alert(1)"), `<div></div>`},
		{"attribute name with a bracket", html.Div().Attribute("a><script", "1"), `<div></div>`},
		{"attribute name with a slash", html.Div().Attribute("a/", "1"), `<div></div>`},
		{"attribute name with an equals sign", html.Div().Attribute("a=b", "1"), `<div></div>`},
		{"empty attribute name", html.Div().Attribute("", "1"), `<div></div>`},
		{"data name breaking out", html.Div().Data(`x" onclick="alert(1)`, "1"), `<div></div>`},
		{"framework attribute names", html.Div().Attribute("@click", "open = true").Attribute(":class", "{ on }").Attribute("x-on:keyup.enter", "go()"), `<div @click="open = true" :class="{ on }" x-on:keyup.enter="go()"></div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.element.Render()); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestTagRejectsAnInvalidName(t *testing.T) {
	for _, name := range []string{"", "1h", "div onclick", "script><", `a"`} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("Tag(%q) didn't panic", name)
				}
			}()
			html.Tag(name)
		})
	}
}

func TestTagAcceptsCustomElements(t *testing.T) {
	if got, want := string(html.Tag("my-Widget2").Render()), `<my-widget2></my-widget2>`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
