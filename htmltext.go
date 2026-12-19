package gcontactparse

import (
	"strings"

	"golang.org/x/net/html"
)

// htmlToPlainText converts an HTML email body to readable plain text as a fallback
// when text/plain is absent.
func htmlToPlainText(rawHTML string) string {
	doc, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return rawHTML
	}

	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			switch tag {
			case "style", "script", "head", "noscript", "title":
				return
			case "br":
				b.WriteByte('\n')
				return
			case "p", "div", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "table", "section", "article":
				b.WriteByte('\n')
			case "li":
				b.WriteString("\n- ")
			case "td", "th":
				b.WriteByte(' ')
			}
		}

		if n.Type == html.TextNode {
			text := strings.ReplaceAll(n.Data, "\u00a0", " ")
			b.WriteString(text)
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}

		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			switch tag {
			case "p", "div", "tr", "li", "h1", "h2", "h3", "h4", "h5", "h6":
				b.WriteByte('\n')
			}
		}
	}
	walk(doc)

	lines := strings.Split(strings.ReplaceAll(b.String(), "\r\n", "\n"), "\n")
	cleaned := make([]string, 0, len(lines))
	blankRun := 0
	for _, ln := range lines {
		s := strings.TrimSpace(ln)
		if s == "" {
			blankRun++
			if blankRun <= 2 {
				cleaned = append(cleaned, "")
			}
			continue
		}
		blankRun = 0
		cleaned = append(cleaned, s)
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}
