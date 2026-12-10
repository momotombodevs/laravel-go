# html

A fluent builder for HTML elements and forms in Laravel Go views. A form built for the request adds the CSRF token and the `_method` field for `PUT`, `PATCH`, and `DELETE`. Its fields fill themselves from the old input of a failed submission, then from a bound model, then from a default. A field whose name has a validation error gets an error class and `aria-invalid="true"`. Elements are immutable, and every attribute value and text is escaped when they render.

A Go port of [`spatie/laravel-html`](https://github.com/spatie/laravel-html). Community package, not affiliated with Laravel.

## Installation

```shell
go get github.com/momotombodevs/laravel-go/html
```

Add the package to `Packages` in `bootstrap/app.go`:

```go
import "github.com/momotombodevs/laravel-go/html"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{html.New()},
		// ...
	}
}
```

## Configuration

| Variable | Default | What it does |
| --- | --- | --- |
| `HTML_ERROR_CLASS` | `is-invalid` | The class a form field gets when its name has a validation error. Separate several classes with spaces: `border-red-500 ring-1`. |

Laravel reads a blank variable as unset, so turn the class off in code. The field still gets `aria-invalid="true"`, which Tailwind styles with `aria-invalid:border-red-500`:

```go
html.New(func(cfg *html.Config) { cfg.ErrorClass = "" })
```

## Forms in views

`htmlForm` builds a form for the request a view renders for. Pass the method and, optionally, the action. Without an action, the form posts to its own page. `Open` writes the start tag with the hidden `_method` and `_token` fields, and `Close` writes the end tag. A `GET` form gets neither hidden field.

Each field is an element. A view escapes every value that isn't `template.HTML`, so output an element with `Render`:

```html
<!-- resources/views/posts/edit.html -->

{{$form := (htmlForm "PUT" (route "posts.update" "post" .Post.ID)).Model .Post}}

{{$form.Open}}
    {{($form.Label "title" "Title").Render}}
    {{(($form.Text "title").Placeholder "A good title").Render}}
    {{with error "title"}}<p class="error">{{.}}</p>{{end}}

    {{($form.Select "status" .Statuses).Render}}

    {{(($form.Hidden "published").Value 0).Render}}
    {{($form.Checkbox "published").Render}}

    {{range .AllTags}}
        {{(($form.Checkbox "tags[]").Value .).Render}}
    {{end}}

    {{($form.Date "publish_on").Render}}
    {{($form.Textarea "body").Render}}
    {{($form.Submit "Save").Render}}
{{$form.Close}}
```

```go
func Edit(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	return web.View("posts.edit", map[string]any{
		"Post":     post,
		"Statuses": []html.Option{{Value: "draft", Label: "Draft"}, {Value: "published", Label: "Published"}},
		"AllTags":  []string{"go", "php", "rust"},
	})
}
```

Methods that take no arguments chain without parentheses, as in `{{($form.Text "title").Required.Render}}`. Show the field's message with Laravel's own `error` helper, as above.

### Where a field's value comes from

Each field reads its value in this order:

1. The old input of a failed submission, so the user sees what they typed. A field they emptied stays empty.
2. The form's model. Set it with `Model`. It can be a struct or a pointer to one, or a map with string keys. A struct field matches by its `form` tag, then its `json` tag, then its name in any case.
3. The default passed after the name: `{{($form.Text "nickname" "anonymous").Render}}`.

A name with brackets reads a nested value, so `address[city]` reads `address.city`, and `items[0][qty]` reads the first item's `qty`. A time shows in the input's layout, so a date input shows `2026-03-04`. A password field never shows a value, so a model's password hash never reaches the page. To set a value no matter what, call `Value`, which replaces the field's value. `Checked` does the same for a checkbox.

A select menu selects the options that match the field's value. A checkbox is checked when its value matches, and the model's value may be a `bool`, or a list for boxes that share a name like `tags[]`. A browser sends nothing for an unchecked box, so put a hidden field with the same name and a fixed `Value` before it. Then the box stays unchecked after a failed submission.

### Error bags and uploads

For a page with several forms, read each form's errors from its [bag](https://laravel.com/go/docs/validation#pages-with-several-forms):

```html
{{$login := (htmlForm "POST" (route "login")).Bag "login"}}
```

A form with a file input sends `multipart/form-data` with `AcceptsFiles`. The `_method` field comes before every field, where Laravel looks for it:

```html
{{$form := ((htmlForm "PATCH" (route "avatar.update")).AcceptsFiles).Class "stack"}}
{{$form.Open}}{{($form.File "avatar").Render}}{{$form.Close}}
```

## Forms in handlers

`html.NewForm` builds the same form in a handler, for a fragment that htmx swaps in place:

```go
func DeleteButton(r *web.Request) *web.Response {
	form := html.NewForm(r, "DELETE", "/posts/"+r.PathValue("post"))

	return web.HTML(string(form.Open() + form.Submit("Delete").Render() + form.Close()))
}
```

The zero `html.Form` has no request, so its fields take their values from its model and defaults only.

Inertia pages don't need this package: Inertia forms keep the user's input in the browser and read errors from props.

## Elements in Go

Every element has a constructor: `A`, `Button` (`type="button"`, so it doesn't submit), `Submit`, `Div`, `Span`, `Img`, `Label`, `Input`, `Text`, `Email`, `Password`, `Number`, `Date`, `Hidden`, `File`, `Checkbox`, `Radio`, `Textarea`, `Select`. Use `Tag` for any other tag:

```go
card := html.Div(
	html.Tag("h2").Text(post.Title),
	html.A(postURL, "Read more").Class("link"),
).Class("card").ClassIf(post.Featured, "card-featured").Data("id", post.ID)

markup := card.Render() // template.HTML
```

Each method returns a changed copy, so one element can be the base of others. The methods are:

- Attributes: `Attribute`, `AttributeIf`, `Attributes`, `ForgetAttribute`, `ID`, `Data`, `Placeholder`, and `Value`.
- Classes: `Class` and `ClassIf`.
- Boolean attributes: `Required`, `Disabled`, `Readonly`, `Autofocus`, `Multiple`, and `Checked`.
- Children: `Children`, `Text`, and `HTML`.
- Conditional changes: `If` and `Unless`.
- Output: `Render`, `Open`, `Close`, and `String`.

`Attribute` renders `true` as a bare attribute (`disabled`) and removes the attribute for `false` or `nil`. `Attributes` takes the map a view's `dict` builds.

A select menu takes its options in order. Options that share a `Group` go in one `<optgroup>`:

```go
html.Select("country", []html.Option{
	{Value: "ni", Label: "Nicaragua", Group: "Americas"},
	{Value: "nl", Label: "Netherlands", Group: "Europe"},
}).Placeholder("Choose a country").Value("ni")
```

## Security

An element renders as `template.HTML`, so `html/template` doesn't check it again. The package does the same checks first:

- Every attribute value, class, and text is escaped.
- Attribute names are lowercased. `Attribute` ignores a name that can't be an attribute name (one with a space, a quote, `<`, `>`, `/`, or `=`), so a name built from input can't break out of the tag. `Tag` panics on an invalid tag name.
- Each value is checked as `html/template` checks the same attribute, with its [`attrType`](https://cs.opensource.google/go/go/+/master:src/html/template/attr.go) rules. These apply to every path: `Attribute`, `Attributes`, `Data`, `A`, `Img`, and the action of `htmlForm` and `NewForm`.
  - A URL attribute takes only `http`, `https`, `mailto`, `tel`, and relative URLs. This covers `href`, `src`, `action`, `formaction`, `poster`, `cite`, `data`, `xlink:href`, and any name holding `src`, `uri`, or `url`, like `data-url`. Any other URL, like `javascript:`, `data:`, or `java\tscript:`, renders as `#ZgotmplZ`. A `srcset` gets the same check for each image.
  - An event handler (`onclick`, `ONCLICK`, `data-onclick`) is left out.
  - A `style` or `srcdoc` attribute renders `ZgotmplZ`.
  - A meta refresh to an unsafe URL renders `ZgotmplZ` in place of its `content`.
- A `script` or `style` element renders no text, since escaping doesn't stop text from running as code there.

To pass a value you trust, give it the `html/template` type for its attribute. Build these types in Go, from values you control:

```go
html.Tag("a").Attribute("href", template.URL("javascript:void(0)"))
html.Div().Attribute("onclick", template.JS("openMenu()"))
html.Div().Attribute("style", template.CSS("color: red"))
html.Tag("iframe").Attribute("srcdoc", template.HTML(trustedPage))
html.Tag("script").HTML(template.HTML(trustedScript))
```

Only `HTML`, a `template.HTML` child, and these typed values render as they are. Unlike `html/template`, the package allows `tel:` links. It also rejects every plain `style` value, where `html/template` allows some.

## Differences from the PHP package

- There is no global `html()` builder that holds the model. A form is a value: `htmlForm` in views, `html.NewForm` in handlers, each with its own `Model`. There's no `modelForm` or `closeModelForm`.
- A field's value comes from old input, then the model, then the default, field by field, as Laravel Go's `old` helper reads it. The PHP package lets a default beat the model, and ignores the model once any old input exists.
- Fields with a validation error get a class and `aria-invalid="true"`. The PHP package has no such marking.
- Views output an element with `Render`, because `html/template` escapes any other value.
- `Element(tag)` is `Tag(name)`, since Go doesn't allow a function and a type with the same name. `Button` sets `type="button"`, and hidden inputs and inputs named `name[]` get no `id`, since an id must be unique.
- Not ported: macros, the magic `...If` methods (use `AttributeIf`, `ClassIf`, or `If`), `mailto`, `tel`, `fieldset`, `legend`, `p`, `i`, `reset`, `range`, `time`, `datetime`, `class()`, `style`, `aria`, and `route()` on links and forms. Use `Attribute`, `Tag`, `Input` with the type, and Laravel's `route` helper instead.
