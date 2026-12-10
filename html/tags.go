package html

import "strings"

// A returns a link to href with the text. An empty href leaves the
// attribute out.
func A(href, text string) Element {
	return Tag("a").AttributeIf(href != "", "href", href).Text(text)
}

// Button returns a button of type "button" with the text, which doesn't
// submit the form it's in.
func Button(text string) Element {
	return Tag("button").Attribute("type", "button").Text(text)
}

// Submit returns a button of type "submit" with the text.
func Submit(text string) Element {
	return Tag("button").Attribute("type", "submit").Text(text)
}

// Div returns a div with the children, as Element.Children adds them.
func Div(children ...any) Element {
	return Tag("div").Children(children...)
}

// Span returns a span with the children, as Element.Children adds them.
func Span(children ...any) Element {
	return Tag("span").Children(children...)
}

// Img returns an image of src with the alternative text, which may be
// empty for a decorative image.
func Img(src, alt string) Element {
	return Tag("img").Attribute("src", src).Attribute("alt", alt)
}

// Label returns a label with the text for the field whose id is forID. An
// empty forID leaves the for attribute out.
func Label(forID, text string) Element {
	return Tag("label").AttributeIf(forID != "", "for", forID).Text(text)
}

// Input returns an input of the type with the name, and the name as its id
// so a label can point to it. A hidden input gets no id, nor does an input
// whose name ends in [], since several inputs share such a name and an id
// must be unique. An empty type or name leaves that attribute out.
func Input(typ, name string) Element {
	return Tag("input").
		AttributeIf(typ != "", "type", typ).
		AttributeIf(name != "", "name", name).
		AttributeIf(name != "" && typ != "hidden" && !strings.HasSuffix(name, "[]"), "id", name)
}

// Text returns a text input with the name.
func Text(name string) Element {
	return Input("text", name)
}

// Email returns an email input with the name.
func Email(name string) Element {
	return Input("email", name)
}

// Password returns a password input with the name.
func Password(name string) Element {
	return Input("password", name)
}

// Number returns a number input with the name.
func Number(name string) Element {
	return Input("number", name)
}

// Date returns a date input with the name.
func Date(name string) Element {
	return Input("date", name)
}

// Hidden returns a hidden input with the name and value.
func Hidden(name string, value any) Element {
	return Input("hidden", name).Value(value)
}

// File returns a file input with the name.
func File(name string) Element {
	return Input("file", name)
}

// Checkbox returns a checkbox with the name and the value 1.
func Checkbox(name string) Element {
	return Input("checkbox", name).Attribute("value", "1")
}

// Radio returns a radio button with the name and value. Its id is the name
// and the value joined by an underscore (color_dark-blue), so each button of
// a group has its own.
func Radio(name string, value any) Element {
	return Input("radio", name).ID(radioID(name, display(value))).Attribute("value", value)
}

// Textarea returns a textarea with the name, and the name as its id.
func Textarea(name string) Element {
	return Tag("textarea").
		AttributeIf(name != "", "name", name).
		AttributeIf(name != "", "id", name)
}

func radioID(name, value string) string {
	var slug strings.Builder
	dash := false
	for _, r := range strings.ToLower(value) {
		if ('a' <= r && r <= 'z') || ('0' <= r && r <= '9') {
			if dash && slug.Len() > 0 {
				slug.WriteByte('-')
			}
			slug.WriteRune(r)
			dash = false

			continue
		}
		dash = true
	}
	if slug.Len() == 0 {
		return name
	}

	return name + "_" + slug.String()
}
