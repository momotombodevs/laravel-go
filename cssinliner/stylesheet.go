package cssinliner

import (
	"regexp"
	"strings"

	"github.com/andybalholm/cascadia"
)

type stylesheet struct {
	rules     []rule
	styleOnly []string
}

type rule struct {
	selector     cascadia.Sel
	declarations []declaration
}

type declaration struct {
	property  string
	value     string
	important bool
}

// cascadia parses these pseudo-classes but never matches them.
var dynamicPseudoClass = regexp.MustCompile(`(?i):(hover|active|focus|visited|target)\b`)

func parseStylesheet(css string) stylesheet {
	css = stripComments(css)
	var sheet stylesheet
	for i := skipSpace(css, 0); i < len(css); i = skipSpace(css, i) {
		open := indexOutsideBlocks(css, i, "{;")
		if open == len(css) {
			break
		}
		if css[open] == ';' {
			if css[i] == '@' {
				sheet.styleOnly = append(sheet.styleOnly, strings.TrimSpace(css[i:open+1]))
			}
			i = open + 1
			continue
		}
		end := indexOutsideBlocks(css, open+1, "}")
		if css[i] == '@' {
			sheet.styleOnly = append(sheet.styleOnly, strings.TrimSpace(css[i:min(end+1, len(css))]))
		} else {
			sheet.add(css[i:open], css[open+1:end])
		}
		i = end + 1
	}

	return sheet
}

func (s *stylesheet) add(prelude, block string) {
	declarations := parseDeclarations(block)
	if len(declarations) == 0 {
		return
	}
	var kept []string
	for _, selector := range split(prelude, ",") {
		selector = strings.TrimSpace(selector)
		sel, err := cascadia.ParseWithPseudoElement(selector)
		if err != nil || sel.PseudoElement() != "" || dynamicPseudoClass.MatchString(selector) {
			kept = append(kept, selector)
			continue
		}
		s.rules = append(s.rules, rule{selector: sel, declarations: declarations})
	}
	if len(kept) > 0 {
		s.styleOnly = append(s.styleOnly, strings.Join(kept, ", ")+" {"+block+"}")
	}
}

func parseDeclarations(block string) []declaration {
	var declarations []declaration
	for _, part := range split(block, ";") {
		property, value, ok := strings.Cut(part, ":")
		property, value = strings.TrimSpace(property), strings.TrimSpace(value)
		if !ok || !isProperty(property) || value == "" {
			continue
		}
		if !strings.HasPrefix(property, "--") {
			property = strings.ToLower(property)
		}
		value, important := cutImportant(value)
		declarations = append(declarations, declaration{property: property, value: value, important: important})
	}

	return declarations
}

func isProperty(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if c != '-' && c != '_' && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}

	return true
}

func cutImportant(value string) (string, bool) {
	const important = "important"
	n := len(value) - len(important)
	if n < 1 || !strings.EqualFold(value[n:], important) {
		return value, false
	}
	rest, ok := strings.CutSuffix(strings.TrimSpace(value[:n]), "!")
	if !ok {
		return value, false
	}

	return strings.TrimSpace(rest), true
}

func split(s, sep string) []string {
	var parts []string
	for i := 0; ; {
		end := indexOutsideBlocks(s, i, sep)
		parts = append(parts, s[i:end])
		if end == len(s) {
			return parts
		}
		i = end + 1
	}
}

func indexOutsideBlocks(s string, i int, stops string) int {
	depth := 0
	for ; i < len(s); i++ {
		c := s[i]
		if depth == 0 && strings.IndexByte(stops, c) >= 0 {
			return i
		}
		switch c {
		case '\\':
			i++
		case '"', '\'':
			i = endOfString(s, i)
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth = max(depth-1, 0)
		}
	}

	return len(s)
}

func endOfString(s string, i int) int {
	quote := s[i]
	for i++; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case quote, '\n':
			return i
		}
	}

	return len(s)
}

func stripComments(css string) string {
	if !strings.Contains(css, "/*") {
		return css
	}
	var b strings.Builder
	for i := 0; i < len(css); {
		switch {
		case css[i] == '\\':
			end := min(i+2, len(css))
			b.WriteString(css[i:end])
			i = end
		case css[i] == '"' || css[i] == '\'':
			end := min(endOfString(css, i)+1, len(css))
			b.WriteString(css[i:end])
			i = end
		case strings.HasPrefix(css[i:], "/*"):
			end := strings.Index(css[i+2:], "*/")
			if end < 0 {
				return b.String()
			}
			b.WriteByte(' ')
			i += end + 4
		default:
			b.WriteByte(css[i])
			i++
		}
	}

	return b.String()
}

func skipSpace(s string, i int) int {
	for i < len(s) {
		switch {
		case strings.IndexByte(" \t\n\r\f", s[i]) >= 0:
			i++
		// Old email templates wrap their CSS in an HTML comment.
		case strings.HasPrefix(s[i:], "<!--"):
			i += len("<!--")
		case strings.HasPrefix(s[i:], "-->"):
			i += len("-->")
		default:
			return i
		}
	}

	return i
}
