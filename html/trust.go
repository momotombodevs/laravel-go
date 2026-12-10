package html

import (
	"html/template"
	"slices"
	"strings"
)

// filterFailsafe is the value html/template writes in place of one it
// rejects, so a page shows the same marker whichever of the two built it.
const filterFailsafe = "ZgotmplZ"

type attributeKind int

const (
	plainAttribute attributeKind = iota
	urlAttribute
	srcsetAttribute
	scriptAttribute
	styleAttribute
	markupAttribute
)

var urlAttributes = []string{
	"action", "archive", "background", "cite", "classid", "codebase", "data",
	"formaction", "href", "icon", "longdesc", "manifest", "poster", "profile",
	"src", "usemap", "xmlns",
}

// kindOf classifies a lowercase attribute name as html/template's attrType
// does, so a value meets the rules it would meet in a template.
func kindOf(name string) attributeKind {
	if short, ok := strings.CutPrefix(name, "data-"); ok {
		name = short
	} else if prefix, short, ok := strings.Cut(name, ":"); ok {
		if prefix == "xmlns" {
			return urlAttribute
		}
		name = short
	}

	switch {
	case slices.Contains(urlAttributes, name):
		return urlAttribute
	case name == "srcset":
		return srcsetAttribute
	case name == "style":
		return styleAttribute
	case name == "srcdoc":
		return markupAttribute
	case strings.HasPrefix(name, "on"):
		return scriptAttribute
	case strings.Contains(name, "src"), strings.Contains(name, "uri"), strings.Contains(name, "url"):
		return urlAttribute
	}

	return plainAttribute
}

func attributeText(name string, value any) (string, bool) {
	switch kindOf(name) {
	case urlAttribute:
		if url, ok := value.(template.URL); ok {
			return string(url), true
		}

		return filterURL(display(value)), true
	case srcsetAttribute:
		if srcset, ok := value.(template.Srcset); ok {
			return string(srcset), true
		}

		return filterSrcset(display(value)), true
	case scriptAttribute:
		script, ok := value.(template.JS)

		return string(script), ok
	case styleAttribute:
		if style, ok := value.(template.CSS); ok {
			return string(style), true
		}

		return filterFailsafe, true
	case markupAttribute:
		if markup, ok := value.(template.HTML); ok {
			return string(markup), true
		}

		return filterFailsafe, true
	}

	return display(value), true
}

func filterURL(url string) string {
	if !safeURL(url) {
		return "#" + filterFailsafe
	}

	return url
}

// safeURL reports whether a URL is relative or has a scheme that can't run
// script. A scheme is what comes before the first colon when no slash does,
// as html/template's isSafeURL reads it, so "java\tscript:" is a scheme too.
func safeURL(url string) bool {
	scheme, _, ok := strings.Cut(url, ":")
	if !ok || strings.Contains(scheme, "/") {
		return true
	}

	return slices.ContainsFunc([]string{"http", "https", "mailto", "tel"}, func(safe string) bool {
		return strings.EqualFold(scheme, safe)
	})
}

func filterSrcset(srcset string) string {
	candidates := strings.Split(srcset, ",")
	for i, candidate := range candidates {
		fields := strings.Fields(candidate)
		if len(fields) == 0 || !safeURL(fields[0]) || len(fields) > 2 || (len(fields) == 2 && !alphanumeric(fields[1])) {
			candidates[i] = "#" + filterFailsafe
		}
	}

	return strings.Join(candidates, ",")
}

func alphanumeric(s string) bool {
	for _, r := range s {
		switch {
		case 'a' <= r && r <= 'z', 'A' <= r && r <= 'Z', '0' <= r && r <= '9':
		default:
			return false
		}
	}

	return true
}

// safeRefresh checks the URL a meta refresh navigates to, which runs a
// javascript: URL in some browsers.
func safeRefresh(content string) bool {
	i := strings.Index(strings.ToLower(content), "url")
	if i < 0 {
		return true
	}
	rest := strings.TrimLeft(content[i+3:], " \t\n\f\r")
	url, ok := strings.CutPrefix(rest, "=")
	if !ok {
		return safeRefresh(rest)
	}
	url, _, _ = strings.Cut(url, ";")

	return safeURL(strings.Trim(url, " \t\n\f\r'\""))
}
