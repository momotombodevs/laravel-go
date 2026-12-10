package html

// Option is one choice of a select menu.
type Option struct {
	// Value is what the browser sends when the option is selected. It
	// renders as a view displays it, so the number 3 is "3".
	Value any
	// Label is the text the option shows.
	Label string
	// Group puts the option in an optgroup with this label. Options with the
	// same Group share one optgroup, placed where the first of them is.
	Group string
}

// Select returns a select menu with the name and the options, and the name
// as its id. Select an option with Element.Value, or build the menu with
// [Form.Select] to select the one the user or the model chose.
func Select(name string, options []Option) Element {
	var children []Element
	groups := map[string]int{}
	for _, o := range options {
		option := Tag("option").Attribute("value", display(o.Value)).Text(o.Label)
		if o.Group == "" {
			children = append(children, option)

			continue
		}
		i, ok := groups[o.Group]
		if !ok {
			i = len(children)
			groups[o.Group] = i
			children = append(children, Tag("optgroup").Attribute("label", o.Group))
		}
		children[i] = children[i].Children(option)
	}

	return Tag("select").
		AttributeIf(name != "", "name", name).
		AttributeIf(name != "", "id", name).
		Children(children)
}
