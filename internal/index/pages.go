package index

import (
	"io"
	"strings"

	"golang.org/x/net/html"
)

// PageBreak sépare les pages d'un PDF dans le texte indexé, pour pouvoir l'ouvrir à la bonne.
const PageBreak = "\f"

// pagesText lit la réponse HTML de Tika, où chaque page d'un PDF est un <div class="page">.
func pagesText(r io.Reader) (string, error) {
	z := html.NewTokenizer(r)
	var b strings.Builder
	inBody, pages := false, 0
	for b.Len() < maxText {
		switch z.Next() {
		case html.ErrorToken:
			if z.Err() != io.EOF {
				return "", z.Err()
			}
			return cleanText(b.String()), nil
		case html.TextToken:
			if inBody {
				b.Write(z.Text())
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := z.TagName()
			switch string(name) {
			case "body":
				inBody = true
			case "br":
				b.WriteByte('\n')
			case "div":
				for more {
					var key, val []byte
					key, val, more = z.TagAttr()
					if string(key) == "class" && string(val) == "page" {
						if pages++; pages > 1 {
							b.WriteString(PageBreak)
						}
					}
				}
			}
		case html.EndTagToken:
			switch name, _ := z.TagName(); string(name) {
			case "p", "div", "li", "tr", "h1", "h2", "h3":
				b.WriteByte('\n')
			case "td", "th":
				b.WriteByte(' ')
			}
		}
	}
	return cleanText(b.String()[:maxText]), nil
}

// cleanText : PostgreSQL refuse l'octet nul et l'UTF-8 invalide (coupure au milieu d'un caractère).
func cleanText(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
}
