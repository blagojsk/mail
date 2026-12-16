// Package htmlesc is NOT API: the escaping [mail.TemplateRenderer] applies to every value it
// substitutes into a template's HTML body.
//
// A variable is data. It is a customer's name, an address they typed, a note they wrote, and in an
// HTML body unescaped data is markup: <b> changes the rendering, <a href=...> adds a link the
// template author never wrote, and a value ending a quoted attribute rewrites the element around
// it. The template author writes the markup; the renderer writes text into it, and this is what
// keeps those two things apart.
//
// Five characters, which is the set that covers both element content and quoted attribute values:
// & first (or it would double-escape the escapes that follow), then <, >, " and '. The apostrophe is
// written &#39; rather than &apos; because the named form is XHTML's and not every HTML client
// resolves it, while the numeric one is universal. The standard library's html.EscapeString writes
// &#34; for the double quote, so it is not used.
package htmlesc

import "strings"

// Escape returns value with the five markup characters replaced by their entities.
func Escape(value string) string {
	var out strings.Builder
	out.Grow(len(value))
	for i := 0; i < len(value); i++ {
		switch c := value[i]; c {
		case '&':
			out.WriteString("&amp;")
		case '<':
			out.WriteString("&lt;")
		case '>':
			out.WriteString("&gt;")
		case '"':
			out.WriteString("&quot;")
		case '\'':
			out.WriteString("&#39;")
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}
