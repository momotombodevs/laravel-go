package html_test

import (
	"html/template"
	"net/url"
	"testing"

	"github.com/momotombodevs/laravel-go/html"
)

func TestUnsafeAttributeValuesAreFiltered(t *testing.T) {
	tests := []struct {
		name    string
		element html.Element
		want    string
	}{
		{"javascript href", html.A("javascript:alert(document.domain)", "x"), `<a href="#ZgotmplZ">x</a>`},
		{"uppercase scheme", html.A("JAVASCRIPT:alert(1)", "x"), `<a href="#ZgotmplZ">x</a>`},
		{"leading space", html.A(" javascript:alert(1)", "x"), `<a href="#ZgotmplZ">x</a>`},
		{"tab in the scheme", html.A("java\tscript:alert(1)", "x"), `<a href="#ZgotmplZ">x</a>`},
		{"newline in the scheme", html.A("java\nscript:alert(1)", "x"), `<a href="#ZgotmplZ">x</a>`},
		{"data URL", html.A("data:text/html,<script>alert(1)</script>", "x"), `<a href="#ZgotmplZ">x</a>`},
		{"vbscript", html.A("vbscript:msgbox(1)", "x"), `<a href="#ZgotmplZ">x</a>`},
		{"encoded colon stays inert", html.A("javascript&#58;alert(1)", "x"), `<a href="javascript&amp;#58;alert(1)">x</a>`},
		{"image src", html.Img("javascript:alert(1)", ""), `<img src="#ZgotmplZ" alt="">`},
		{"uppercase attribute name", html.Div().Attribute("HREF", "javascript:alert(1)"), `<div href="#ZgotmplZ"></div>`},
		{"formaction", html.Submit("Go").Attribute("formaction", "javascript:alert(1)"), `<button type="submit" formaction="#ZgotmplZ">Go</button>`},
		{"poster", html.Tag("video").Attribute("poster", "javascript:alert(1)"), `<video poster="#ZgotmplZ"></video>`},
		{"cite", html.Tag("blockquote").Attribute("cite", "javascript:alert(1)"), `<blockquote cite="#ZgotmplZ"></blockquote>`},
		{"object data", html.Tag("object").Attribute("data", "javascript:alert(1)"), `<object data="#ZgotmplZ"></object>`},
		{"xlink:href", html.Tag("use").Attribute("xlink:href", "javascript:alert(1)"), `<use xlink:href="#ZgotmplZ"></use>`},
		{"data-url", html.Div().Data("url", "javascript:alert(1)"), `<div data-url="#ZgotmplZ"></div>`},
		{"srcset", html.Img("/a.png", "").Attribute("srcset", "javascript:alert(1) 1x, /b.png 2x"), `<img src="/a.png" alt="" srcset="#ZgotmplZ, /b.png 2x">`},
		{"onclick", html.Div().Attribute("onclick", "alert(1)"), `<div></div>`},
		{"ONCLICK", html.Div().Attribute("ONCLICK", "alert(1)"), `<div></div>`},
		{"onerror", html.Img("x", "a").Attribute("onerror", "alert(1)"), `<img src="x" alt="a">`},
		{"data-onclick", html.Div().Data("onclick", "alert(1)"), `<div></div>`},
		{"style", html.Div().Attribute("style", "background:url(javascript:alert(1))"), `<div style="ZgotmplZ"></div>`},
		{"srcdoc", html.Tag("iframe").Attribute("srcdoc", "<script>alert(1)</script>"), `<iframe srcdoc="ZgotmplZ"></iframe>`},
		{"meta refresh", html.Tag("meta").Attribute("http-equiv", "refresh").Attribute("content", "0; URL='javascript:alert(1)'"), `<meta http-equiv="refresh" content="ZgotmplZ">`},
		{"attributes map", html.Div().Attributes(map[string]any{"href": "javascript:alert(1)", "onclick": "alert(1)", "style": "x"}), `<div href="#ZgotmplZ" style="ZgotmplZ"></div>`},
		{"script text", html.Tag("script").Text("alert(1)"), `<script></script>`},
		{"style text", html.Tag("style").Children("body{background:red}"), `<style></style>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.element.Render()); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestSafeAndTrustedValuesPass(t *testing.T) {
	tests := []struct {
		name    string
		element html.Element
		want    string
	}{
		{"https", html.A("https://example.com/a?b=1", "x"), `<a href="https://example.com/a?b=1">x</a>`},
		{"http", html.A("HTTP://example.com", "x"), `<a href="HTTP://example.com">x</a>`},
		{"mailto", html.A("mailto:ada@example.com", "x"), `<a href="mailto:ada@example.com">x</a>`},
		{"tel", html.A("tel:+50522223333", "x"), `<a href="tel:+50522223333">x</a>`},
		{"relative path", html.A("/posts/1", "x"), `<a href="/posts/1">x</a>`},
		{"relative path with a colon", html.A("docs/a:b", "x"), `<a href="docs/a:b">x</a>`},
		{"fragment", html.A("#top", "x"), `<a href="#top">x</a>`},
		{"template.URL", html.Tag("a").Attribute("href", template.URL("javascript:void(0)")), `<a href="javascript:void(0)"></a>`},
		{"template.Srcset", html.Img("/a.png", "").Attribute("srcset", template.Srcset("/a.png 1x, /b.png 2x")), `<img src="/a.png" alt="" srcset="/a.png 1x, /b.png 2x">`},
		{"template.JS", html.Div().Attribute("onclick", template.JS("open()")), `<div onclick="open()"></div>`},
		{"template.CSS", html.Div().Attribute("style", template.CSS("color: red")), `<div style="color: red"></div>`},
		{"template.HTML srcdoc", html.Tag("iframe").Attribute("srcdoc", template.HTML("<b>hi</b>")), `<iframe srcdoc="&lt;b&gt;hi&lt;/b&gt;"></iframe>`},
		{"safe meta refresh", html.Tag("meta").Attribute("content", "5; url=/posts"), `<meta content="5; url=/posts">`},
		{"trusted script", html.Tag("script").HTML("go()"), `<script>go()</script>`},
		{"plain attribute", html.Div().Attribute("title", "javascript:alert(1)"), `<div title="javascript:alert(1)"></div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.element.Render()); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestFormActionsAreFiltered(t *testing.T) {
	client := newApp(t)
	hostile := "?to=" + url.QueryEscape("javascript:alert(1)")

	client.Get("/hostile-view" + hostile).AssertOK().AssertSeeHTML(`<form method="POST" action="#ZgotmplZ">`)
	client.Get("/hostile-handler" + hostile).AssertOK().AssertSeeHTML(`<form method="POST" action="#ZgotmplZ">`)
	client.Get("/hostile-view?to=/posts").AssertOK().AssertSeeHTML(`<form method="POST" action="/posts">`)
}
