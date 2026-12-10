package html

// Config is the package's settings.
type Config struct {
	// ErrorClass is the class a form field gets when its name has a
	// validation error. HTML_ERROR_CLASS sets it, and it is is-invalid unless
	// set. An empty class, which only code can set since Laravel reads a
	// blank variable as unset, adds none, and the field still gets
	// aria-invalid="true".
	ErrorClass string
}
