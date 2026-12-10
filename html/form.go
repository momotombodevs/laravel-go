package html

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/validation"
	"go.laravel.com/view"
	"go.laravel.com/web"
)

// Form is a form built for a request. It renders the form element with the
// CSRF token and, for PUT, PATCH, and DELETE, the _method field. The fields
// it builds take their value from the old input of a failed submission,
// then from its model, then from the default passed to them, and get the
// error class and aria-invalid="true" when their name has a validation
// error. Like an Element, its methods return a changed copy.
//
// A field named with brackets reads the dotted field: address[city] reads
// address.city, and tags[] reads tags.
//
// The zero Form has no request: its fields take their values from its
// model and defaults only, and it renders no form element.
type Form struct {
	element    Element
	source     source
	model      any
	bag        string
	errorClass string
}

type source interface {
	token() string
	value(field string, fallback any) string
	chosen(field, value string, current any) bool
	errors(bag string) validation.Errors
}

// NewForm returns a form for the request, sent with the method to the
// action. An empty action sends it to the page's own URL. NewForm panics
// if the application didn't install the package.
//
// In a view, build the form with htmlForm instead:
// {{$form := htmlForm "PUT" (route "posts.update" "post" .Post.ID)}}.
func NewForm(r *web.Request, method, action string) Form {
	return newForm(requestSource{r}, laravel.ServicesOf[*HTML](r).cfg.ErrorClass, method, action)
}

func newForm(src source, errorClass, method, action string) Form {
	method = strings.ToUpper(strings.TrimSpace(method))
	element := Tag("form").Attribute("method", "POST")
	if method == "GET" {
		element = element.Attribute("method", "GET")
	}
	element = element.AttributeIf(action != "", "action", action)

	if method == "PUT" || method == "PATCH" || method == "DELETE" {
		element = element.Children(Tag("input").
			Attribute("type", "hidden").
			Attribute("name", "_method").
			Attribute("value", method))
	}
	if method != "GET" {
		if token := src.token(); token != "" {
			element = element.Children(Tag("input").
				Attribute("type", "hidden").
				Attribute("name", "_token").
				Attribute("value", token).
				Attribute("autocomplete", "off"))
		}
	}

	return Form{element: element, source: src, errorClass: errorClass}
}

func (h *HTML) viewFuncs(ctx context.Context) template.FuncMap {
	helpers, err := newViewSource(view.Funcs(ctx))

	return template.FuncMap{
		"htmlForm": func(method string, action ...string) (Form, error) {
			switch {
			case err != nil:
				return Form{}, err
			case len(action) > 1:
				return Form{}, errors.New("htmlForm takes a method and at most one action")
			}

			return newForm(helpers, h.cfg.ErrorClass, method, strings.Join(action, "")), nil
		},
	}
}

// Model returns a copy of f whose fields take their values from model when
// the old input doesn't have them. The model may be a struct or a pointer
// to one, whose fields match by their form tag, then their json tag, then
// their name in any case, or a map with string keys.
func (f Form) Model(model any) Form {
	f.model = model

	return f
}

// Bag returns a copy of f whose fields read their validation errors from the
// named error bag, for a page with several forms.
func (f Form) Bag(name string) Form {
	f.bag = name

	return f
}

// Attribute returns a copy of f whose form element has the attribute, as
// Element.Attribute sets it.
func (f Form) Attribute(name string, value any) Form {
	f.element = f.element.Attribute(name, value)

	return f
}

// Class returns a copy of f whose form element has the classes added.
func (f Form) Class(classes ...string) Form {
	f.element = f.element.Class(classes...)

	return f
}

// AcceptsFiles returns a copy of f that sends its fields as
// multipart/form-data, which file inputs need.
func (f Form) AcceptsFiles() Form {
	return f.Attribute("enctype", "multipart/form-data")
}

// Open returns the form's start tag with its hidden CSRF and _method fields.
func (f Form) Open() template.HTML {
	return f.element.Open()
}

// Close returns the form's end tag.
func (f Form) Close() template.HTML {
	return f.element.Close()
}

// Input returns an input of the type with the name, holding the field's
// value. A time from the model or the default shows in the type's layout,
// such as 2006-01-02 for a date input.
func (f Form) Input(typ, name string, fallback ...any) Element {
	field := fieldKey(name)
	element := Input(typ, name)
	if value := f.src().value(field, formatFor(typ, f.current(field, fallback))); value != "" {
		element = element.Attribute("value", value)
	}

	return f.mark(element, field)
}

// Text returns a text input with the name, holding the field's value.
func (f Form) Text(name string, fallback ...any) Element {
	return f.Input("text", name, fallback...)
}

// Email returns an email input with the name, holding the field's value.
func (f Form) Email(name string, fallback ...any) Element {
	return f.Input("email", name, fallback...)
}

// Number returns a number input with the name, holding the field's value.
func (f Form) Number(name string, fallback ...any) Element {
	return f.Input("number", name, fallback...)
}

// Date returns a date input with the name, holding the field's value.
func (f Form) Date(name string, fallback ...any) Element {
	return f.Input("date", name, fallback...)
}

// Hidden returns a hidden input with the name, holding the field's value.
// A hidden field that must always send the same value, like the 0 before a
// checkbox, sets it with Element.Value, which replaces the field's value.
func (f Form) Hidden(name string, fallback ...any) Element {
	return f.Input("hidden", name, fallback...)
}

// Password returns a password input with the name. It never holds a value,
// so a model's password never reaches the page.
func (f Form) Password(name string) Element {
	return f.mark(Password(name), fieldKey(name))
}

// File returns a file input with the name.
func (f Form) File(name string) Element {
	return f.mark(File(name), fieldKey(name))
}

// Textarea returns a textarea with the name, holding the field's value.
func (f Form) Textarea(name string, fallback ...any) Element {
	field := fieldKey(name)

	return f.mark(Textarea(name).Text(f.src().value(field, f.current(field, fallback))), field)
}

// Checkbox returns a checkbox with the name and the value 1, checked when
// the field's value matches it. The model's or the default's value may be a
// bool, or a list for a group of checkboxes that share a name like tags[].
// Change the value with Element.Value.
//
// A browser sends nothing for an unchecked box, so the old input of a
// failed submission doesn't have it. Put a hidden field with the same name
// and a fixed value before the box, and the box stays unchecked.
func (f Form) Checkbox(name string, fallback ...any) Element {
	return f.chosen(Checkbox(name), name, fallback)
}

// Radio returns a radio button with the name and value, checked when the
// field's value matches value.
func (f Form) Radio(name string, value any, fallback ...any) Element {
	return f.chosen(Radio(name, value), name, fallback)
}

// Select returns a select menu with the name and the options, selecting
// the options that match the field's value, or any of its items when the
// value is a list.
func (f Form) Select(name string, options []Option, fallback ...any) Element {
	return f.chosen(Select(name, options), name, fallback)
}

// Label returns a label with the text for the field with the name.
func (f Form) Label(name, text string) Element {
	return Label(name, text)
}

// Submit returns a button of type "submit" with the text.
func (f Form) Submit(text string) Element {
	return Submit(text)
}

func (f Form) chosen(element Element, name string, fallback []any) Element {
	field := fieldKey(name)
	current := f.current(field, fallback)
	src := f.src()

	return f.mark(element.chosenBy(func(value string) bool { return src.chosen(field, value, current) }), field)
}

func (f Form) current(field string, fallback []any) any {
	if value, ok := lookup(f.model, field); ok {
		return value
	}
	if len(fallback) > 0 {
		return fallback[0]
	}

	return nil
}

func (f Form) mark(element Element, field string) Element {
	if len(f.src().errors(f.bag).Messages(field)) == 0 {
		return element
	}

	return element.Class(f.errorClass).Attribute("aria-invalid", "true")
}

func (f Form) src() source {
	if f.source == nil {
		return requestSource{}
	}

	return f.source
}

func fieldKey(name string) string {
	name = strings.TrimSuffix(name, "[]")

	return strings.NewReplacer("][", ".", "[", ".", "]", "").Replace(name)
}

type requestSource struct {
	r *web.Request
}

func (s requestSource) token() string {
	if s.r == nil || !s.r.HasSession() {
		return ""
	}

	return s.r.Session().Token()
}

func (s requestSource) old(field string) (any, bool) {
	if s.r == nil || !s.r.HasSession() {
		return nil, false
	}

	return s.r.Session().OldInput(field)
}

func (s requestSource) value(field string, fallback any) string {
	if old, ok := s.old(field); ok {
		return display(old)
	}

	return display(fallback)
}

func (s requestSource) chosen(field, value string, current any) bool {
	old, submitted := s.old(field)

	return chosen(old, submitted, value, current)
}

func (s requestSource) errors(bag string) validation.Errors {
	if s.r == nil || !s.r.HasSession() {
		return nil
	}

	return s.r.Session().Errors(bag)
}

// viewSource reads the request through Laravel's view helpers, since a view
// function's context doesn't expose the request it renders for.
type viewSource struct {
	csrfToken func() string
	old       func(field string, fallback ...any) string
	selected  func(field string, value, current any) bool
	errorsIn  func(bag ...string) validation.Errors
}

func newViewSource(helpers template.FuncMap) (viewSource, error) {
	var s viewSource
	var ok [4]bool
	s.csrfToken, ok[0] = helpers["csrfToken"].(func() string)
	s.old, ok[1] = helpers["old"].(func(string, ...any) string)
	s.selected, ok[2] = helpers["selected"].(func(string, any, any) bool)
	s.errorsIn, ok[3] = helpers["errors"].(func(...string) validation.Errors)
	for i, name := range []string{"csrfToken", "old", "selected", "errors"} {
		if !ok[i] {
			return viewSource{}, fmt.Errorf("html: Laravel's %s view helper has an unexpected type: install a version of the package made for this Laravel", name)
		}
	}

	return s, nil
}

func (s viewSource) token() string { return s.csrfToken() }

func (s viewSource) value(field string, fallback any) string { return s.old(field, fallback) }

func (s viewSource) chosen(field, value string, current any) bool {
	return s.selected(field, value, current)
}

func (s viewSource) errors(bag string) validation.Errors { return s.errorsIn(bag) }
