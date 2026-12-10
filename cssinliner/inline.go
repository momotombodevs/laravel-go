package cssinliner

import (
	"cmp"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const maxLinkedStylesheet = 1 << 20

func (i *Inliner) inline(document string) (string, error) {
	if !i.enabled || document == "" {
		return document, nil
	}
	doc, err := html.Parse(strings.NewReader(document))
	if err != nil {
		return "", fmt.Errorf("parse the email's HTML: %w", err)
	}

	sheets := []stylesheet{i.files}
	var sources []*html.Node
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Namespace != "" || !forScreens(n) {
			continue
		}
		switch {
		case n.DataAtom == atom.Style:
			sheets = append(sheets, parseStylesheet(textOf(n)))
		case n.DataAtom == atom.Link && strings.EqualFold(strings.TrimSpace(attr(n, "rel")), "stylesheet"):
			css, ok, err := i.linkedStylesheet(attr(n, "href"))
			if err != nil {
				return "", err
			}
			if !ok {
				continue
			}
			sheets = append(sheets, parseStylesheet(css))
		default:
			continue
		}
		sources = append(sources, n)
	}
	if len(sources) == 0 && len(i.files.rules) == 0 && len(i.files.styleOnly) == 0 {
		return document, nil
	}

	var rules []rule
	var styleOnly []string
	for _, sheet := range sheets {
		rules = append(rules, sheet.rules...)
		styleOnly = append(styleOnly, sheet.styleOnly...)
	}
	applyRules(doc, rules)
	for _, n := range sources {
		n.Parent.RemoveChild(n)
	}
	if len(styleOnly) > 0 {
		addStyleElement(doc, strings.Join(styleOnly, "\n"))
	}

	var out strings.Builder
	if err := html.Render(&out, doc); err != nil {
		return "", fmt.Errorf("render the email's HTML: %w", err)
	}

	return out.String(), nil
}

func (i *Inliner) linkedStylesheet(href string) (css string, ok bool, err error) {
	link, err := url.Parse(strings.TrimSpace(href))
	if err != nil || link.Opaque != "" || link.Path == "" {
		return "", false, nil
	}
	name := link.Path
	switch {
	case link.Scheme == "" && link.Host == "":
	case (link.Scheme == "http" || link.Scheme == "https") && strings.EqualFold(link.Host, i.site.Host):
		prefix := strings.TrimSuffix(i.site.Path, "/") + "/"
		if !strings.HasPrefix(name, prefix) {
			return "", false, nil
		}
		name = name[len(prefix):]
	default:
		return "", false, nil
	}

	file, err := os.OpenInRoot(i.public, strings.TrimPrefix(path.Clean("/"+name), "/"))
	if err != nil {
		return "", false, fmt.Errorf("the email links the stylesheet %s, which isn't a file in %s: %w", href, i.public, err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxLinkedStylesheet+1))
	if err != nil {
		return "", false, fmt.Errorf("read the stylesheet %s: %w", href, err)
	}
	if len(data) > maxLinkedStylesheet {
		return "", false, fmt.Errorf("the stylesheet %s is larger than %d bytes", href, maxLinkedStylesheet)
	}

	return string(data), true, nil
}

func applyRules(n *html.Node, rules []rule) {
	for child := range n.ChildNodes() {
		if child.Type != html.ElementNode {
			continue
		}
		switch child.DataAtom {
		case atom.Head, atom.Style, atom.Script, atom.Link, atom.Meta, atom.Title, atom.Base, atom.Template:
			continue
		}
		applyMatchingRules(child, rules)
		applyRules(child, rules)
	}
}

type cascaded struct {
	declaration
	specificity cascadia.Specificity
	inline      bool
}

func applyMatchingRules(n *html.Node, rules []rule) {
	var declarations []cascaded
	for _, r := range rules {
		if r.selector.Match(n) {
			for _, d := range r.declarations {
				declarations = append(declarations, cascaded{declaration: d, specificity: r.selector.Specificity()})
			}
		}
	}
	if len(declarations) == 0 {
		return
	}
	for _, d := range parseDeclarations(attr(n, "style")) {
		declarations = append(declarations, cascaded{declaration: d, inline: true})
	}
	slices.SortStableFunc(declarations, func(a, b cascaded) int {
		return cmp.Or(cmp.Compare(a.origin(), b.origin()), slices.Compare(a.specificity[:], b.specificity[:]))
	})

	var winners []cascaded
	for _, d := range declarations {
		winners = slices.DeleteFunc(winners, func(w cascaded) bool { return w.property == d.property })
		winners = append(winners, d)
	}
	style := make([]string, len(winners))
	for i, w := range winners {
		style[i] = w.property + ": " + w.value
		// A rule's !important already won the cascade here, and inline it
		// would also beat the !important overrides of the @media rules that
		// stay in the <style> element.
		if w.inline && w.important {
			style[i] += " !important"
		}
	}
	setAttr(n, "style", strings.Join(style, "; "))
}

func (d cascaded) origin() int {
	origin := 0
	if d.inline {
		origin++
	}
	if d.important {
		origin += 2
	}

	return origin
}

func addStyleElement(doc *html.Node, css string) {
	for head := range doc.Descendants() {
		if head.Type == html.ElementNode && head.DataAtom == atom.Head {
			style := &html.Node{Type: html.ElementNode, Data: "style", DataAtom: atom.Style}
			// A stylesheet that contains </style would close the element early.
			style.AppendChild(&html.Node{Type: html.TextNode, Data: strings.ReplaceAll(css, "</", `<\/`)})
			head.AppendChild(style)

			return
		}
	}
}

func forScreens(n *html.Node) bool {
	media := strings.ToLower(strings.TrimSpace(attr(n, "media")))

	return media == "" || media == "all" || media == "screen"
}

func textOf(n *html.Node) string {
	var text strings.Builder
	for child := range n.ChildNodes() {
		if child.Type == html.TextNode {
			text.WriteString(child.Data)
		}
	}

	return text.String()
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == name {
			return a.Val
		}
	}

	return ""
}

func setAttr(n *html.Node, name, value string) {
	for i, a := range n.Attr {
		if a.Namespace == "" && a.Key == name {
			n.Attr[i].Val = value

			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: name, Val: value})
}
