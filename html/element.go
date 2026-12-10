package html

import (
	"fmt"
	"html/template"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// Element is an HTML element. Its methods return a changed copy and leave
// the element they're called on as it was, so one element may be the base of
// several others. The zero Element renders nothing.
//
// In a view, output an element with Render: {{($form.Text "title").Render}}.
// A view escapes any other value, so the element would show as text.
type Element struct {
	tag      string
	attrs    []attribute
	classes  []string
	children []child
	choose   func(value string) bool
}

type attribute struct {
	name  string
	value string
	bare  bool
}

type child interface {
	write(b *strings.Builder, choose func(value string) bool)
}

type markup string

func (m markup) write(b *strings.Builder, _ func(value string) bool) {
	b.WriteString(string(m))
}

type text string

func (t text) write(b *strings.Builder, _ func(value string) bool) {
	b.WriteString(template.HTMLEscapeString(string(t)))
}

var voidTags = []string{
	"area", "base", "br", "col", "embed", "hr", "img", "input",
	"link", "meta", "param", "source", "track", "wbr",
}

// Tag returns an element with the tag name, for a tag that has no
// constructor of its own: html.Tag("section"). Tag panics if name isn't a
// valid tag name, since a tag name is written in code, not taken from input.
func Tag(name string) Element {
	if !validTag(name) {
		panic(fmt.Sprintf("html: %q isn't a valid tag name", name))
	}

	return Element{tag: strings.ToLower(name)}
}

// Attribute returns a copy of e with the attribute set to value, replacing
// any value it had. Names are lowercased. A true value renders the attribute
// without a value (disabled), and false or nil removes it. Other values
// render as text, as a view displays them. "class" adds classes, as Class
// does. Attribute ignores a name that isn't a valid attribute name, so a name
// built from input can't break out of the tag.
//
// Values are checked as html/template checks them. A URL attribute, like href,
// src, or action, takes only http, https, mailto, tel, and relative URLs, and
// renders #ZgotmplZ for any other, unless the value is a template.URL. An
// event handler, like onclick, is left out unless its value is a template.JS.
// A style renders ZgotmplZ unless its value is a template.CSS, and a srcdoc
// unless its value is a template.HTML.
func (e Element) Attribute(name string, value any) Element {
	name = strings.ToLower(name)
	if !validAttribute(name) {
		return e
	}
	if name == "class" {
		if value == nil || value == false {
			return e
		}

		return e.Class(display(value))
	}

	switch value := value.(type) {
	case nil:
		return e.ForgetAttribute(name)
	case bool:
		if !value {
			return e.ForgetAttribute(name)
		}

		return e.set(attribute{name: name, bare: true})
	}

	text, ok := attributeText(name, value)
	switch {
	case !ok:
		return e.ForgetAttribute(name)
	case e.tag == "meta" && name == "content" && !safeRefresh(text):
		text = filterFailsafe
	}

	return e.set(attribute{name: name, value: text})
}

// AttributeIf returns a copy of e with the attribute set when condition
// holds, and e itself otherwise.
func (e Element) AttributeIf(condition bool, name string, value any) Element {
	if !condition {
		return e
	}

	return e.Attribute(name, value)
}

// Attributes returns a copy of e with each attribute set, in the order of
// their names, as Attribute sets one. It takes the map that a view's dict
// builds: {{(($form.Text "q").Attributes (dict "autocomplete" "off")).Render}}.
func (e Element) Attributes(attributes map[string]any) Element {
	for _, name := range slices.Sorted(maps.Keys(attributes)) {
		e = e.Attribute(name, attributes[name])
	}

	return e
}

// ForgetAttribute returns a copy of e without the attribute. "class"
// removes every class.
func (e Element) ForgetAttribute(name string) Element {
	name = strings.ToLower(name)
	if name == "class" {
		e.classes = nil

		return e
	}
	e.attrs = slices.DeleteFunc(slices.Clone(e.attrs), func(a attribute) bool { return a.name == name })

	return e
}

// Class returns a copy of e with the classes added. Each argument may hold
// several classes separated by spaces, and a class e already has isn't
// added again.
func (e Element) Class(classes ...string) Element {
	added := slices.Clip(e.classes)
	for _, class := range classes {
		for _, name := range strings.Fields(class) {
			if !slices.Contains(added, name) {
				added = append(added, name)
			}
		}
	}
	e.classes = added

	return e
}

// ClassIf returns a copy of e with the classes added when condition holds,
// and e itself otherwise.
func (e Element) ClassIf(condition bool, classes ...string) Element {
	if !condition {
		return e
	}

	return e.Class(classes...)
}

// ID returns a copy of e with the id attribute.
func (e Element) ID(id string) Element {
	return e.Attribute("id", id)
}

// Data returns a copy of e with the data-name attribute.
func (e Element) Data(name string, value any) Element {
	return e.Attribute("data-"+name, value)
}

// Required returns a copy of e with the required attribute.
func (e Element) Required() Element {
	return e.Attribute("required", true)
}

// Disabled returns a copy of e with the disabled attribute.
func (e Element) Disabled() Element {
	return e.Attribute("disabled", true)
}

// Readonly returns a copy of e with the readonly attribute.
func (e Element) Readonly() Element {
	return e.Attribute("readonly", true)
}

// Autofocus returns a copy of e with the autofocus attribute.
func (e Element) Autofocus() Element {
	return e.Attribute("autofocus", true)
}

// Placeholder returns a copy of e with the placeholder text. On a select
// menu, the placeholder is a first option with an empty value.
func (e Element) Placeholder(text string) Element {
	if e.tag != "select" {
		return e.Attribute("placeholder", text)
	}
	e.children = append([]child{Tag("option").Attribute("value", "").Text(text)}, e.children...)

	return e
}

// Value returns a copy of e holding value. A textarea shows it as its text,
// and a select menu selects the options whose value displays as the same
// text, or matches any item when value is a list. Other elements get the
// value attribute. Value replaces the value a [Form] gave the field.
func (e Element) Value(value any) Element {
	switch e.tag {
	case "textarea":
		return e.Text(display(value))
	case "select":
		return e.chosenBy(func(option string) bool { return matches(value, option) })
	}

	return e.Attribute("value", value)
}

// Checked returns a copy of e, a checkbox or radio button, that is checked
// or not, in place of what a [Form] chose for it.
func (e Element) Checked(checked bool) Element {
	return e.chosenBy(func(string) bool { return checked })
}

// Multiple returns a copy of e with the multiple attribute. A select menu's
// name gets [] at its end, so the browser sends every selected option.
func (e Element) Multiple() Element {
	e = e.Attribute("multiple", true)
	if name, ok := e.attribute("name"); ok && e.tag == "select" && !strings.HasSuffix(name, "[]") {
		e = e.Attribute("name", name+"[]")
	}

	return e
}

// Text returns a copy of e whose content is the text, escaped, in place of
// its children. A script or style element renders no text, since escaping
// doesn't keep text from running as code there: give it trusted code with
// HTML.
func (e Element) Text(content string) Element {
	e.children = []child{text(content)}

	return e
}

// HTML returns a copy of e whose content is the markup, in place of its
// children. The markup renders as it is, so pass only markup you trust.
func (e Element) HTML(trusted template.HTML) Element {
	e.children = []child{markup(trusted)}

	return e
}

// Children returns a copy of e with the children added after its own. A
// child may be an Element, a []Element, a template.HTML that renders as it
// is, or any other value, which renders as escaped text, as Text does. A nil
// child adds nothing. A void element, like an input, renders without
// children.
func (e Element) Children(children ...any) Element {
	added := slices.Clip(e.children)
	for _, c := range children {
		added = appendChild(added, c)
	}
	e.children = added

	return e
}

// If returns change(e) when condition holds, and e itself otherwise.
func (e Element) If(condition bool, change func(e Element) Element) Element {
	if !condition {
		return e
	}

	return change(e)
}

// Unless returns change(e) when condition doesn't hold, and e itself
// otherwise.
func (e Element) Unless(condition bool, change func(e Element) Element) Element {
	return e.If(!condition, change)
}

// Render returns the element as HTML.
func (e Element) Render() template.HTML {
	return escaped(func(b *strings.Builder) { e.write(b, nil) })
}

// Open returns the element's start tag followed by its children, for
// markup that goes between Open and Close.
func (e Element) Open() template.HTML {
	return escaped(func(b *strings.Builder) { e.writeOpen(b, nil) })
}

// Close returns the element's end tag, or nothing for a void element.
func (e Element) Close() template.HTML {
	return escaped(e.writeClose)
}

// String returns the element as HTML.
func (e Element) String() string {
	return string(e.Render())
}

// escaped is the one place markup becomes template.HTML: write escapes every
// attribute value and text it writes, and checks every tag and attribute name.
func escaped(write func(b *strings.Builder)) template.HTML {
	var b strings.Builder
	write(&b)

	return template.HTML(b.String()) //nolint:gosec // write escaped every value and text, as csrfField does
}

func (e Element) write(b *strings.Builder, choose func(value string) bool) {
	e.writeOpen(b, choose)
	e.writeClose(b)
}

func (e Element) writeOpen(b *strings.Builder, choose func(value string) bool) {
	if e.tag == "" {
		return
	}

	value, _ := e.attribute("value")
	selected := e.tag == "option" && choose != nil
	checked := e.tag == "input" && e.choose != nil

	b.WriteString("<" + e.tag)
	if len(e.classes) > 0 {
		b.WriteString(` class="` + template.HTMLEscapeString(strings.Join(e.classes, " ")) + `"`)
	}
	for _, a := range e.attrs {
		if (selected && a.name == "selected") || (checked && a.name == "checked") {
			continue
		}
		b.WriteString(" " + a.name)
		if !a.bare {
			b.WriteString(`="` + template.HTMLEscapeString(a.value) + `"`)
		}
	}
	if selected && choose(value) {
		b.WriteString(" selected")
	}
	if checked && e.choose(value) {
		b.WriteString(" checked")
	}
	b.WriteString(">")

	if e.void() {
		return
	}
	inner := e.choose
	if e.tag == "optgroup" {
		inner = choose
	}
	for _, c := range e.children {
		if _, isText := c.(text); isText && (e.tag == "script" || e.tag == "style") {
			continue
		}
		c.write(b, inner)
	}
}

func (e Element) writeClose(b *strings.Builder) {
	if e.tag != "" && !e.void() {
		b.WriteString("</" + e.tag + ">")
	}
}

func (e Element) void() bool {
	return slices.Contains(voidTags, e.tag)
}

func (e Element) attribute(name string) (string, bool) {
	i := slices.IndexFunc(e.attrs, func(a attribute) bool { return a.name == name })
	if i < 0 {
		return "", false
	}

	return e.attrs[i].value, true
}

func (e Element) set(a attribute) Element {
	attrs := slices.Clone(e.attrs)
	if i := slices.IndexFunc(attrs, func(old attribute) bool { return old.name == a.name }); i >= 0 {
		attrs[i] = a
	} else {
		attrs = append(attrs, a)
	}
	e.attrs = attrs

	return e
}

func (e Element) chosenBy(choose func(value string) bool) Element {
	e.choose = choose

	return e
}

func appendChild(children []child, c any) []child {
	switch c := c.(type) {
	case nil:
		return children
	case Element:
		return append(children, c)
	case []Element:
		for _, el := range c {
			children = append(children, el)
		}

		return children
	case []any:
		for _, item := range c {
			children = appendChild(children, item)
		}

		return children
	case template.HTML:
		return append(children, markup(c))
	}

	return append(children, text(display(c)))
}

func validTag(name string) bool {
	for i, r := range name {
		switch {
		case 'a' <= r && r <= 'z', 'A' <= r && r <= 'Z':
		case i > 0 && ('0' <= r && r <= '9' || r == '-'):
		default:
			return false
		}
	}

	return name != ""
}

func validAttribute(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("\"'<>/=`", r)
	})
}
