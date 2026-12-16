package htmlesc_test

import (
	"testing"

	"github.com/blagojsk/mail/golang/mail/internal/htmlesc"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
)

// The five characters that separate a value from the markup around it, one rule at a time.
func TestEscape(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"ampersandBecomesAnEntity", "Smith & Sons", "Smith &amp; Sons"},
		{"lessThanBecomesAnEntity", "a < b", "a &lt; b"},
		{"greaterThanBecomesAnEntity", "a > b", "a &gt; b"},
		{"doubleQuoteBecomesAnEntity", `say "hi"`, "say &quot;hi&quot;"},
		{"the apostrophe uses the numeric entity, which every HTML client resolves", "it's", "it&#39;s"},
		{"the ampersand is escaped first, so the entities written after it are not re-escaped", "<a>&amp;</a>", "&lt;a&gt;&amp;amp;&lt;/a&gt;"},
		{"aTagIsNeutralisedEntirely", "<script>alert('x')</script>", "&lt;script&gt;alert(&#39;x&#39;)&lt;/script&gt;"},
		{"textWithNothingToEscapeIsUnchanged", "Здраво, Ана", "Здраво, Ана"},
		{"theEmptyStringStaysEmpty", "", ""},
		{"non-ASCII beside markup survives byte for byte", "Ана <Петар>", "Ана &lt;Петар&gt;"},
		{"all five at once", `&<>"'`, "&amp;&lt;&gt;&quot;&#39;"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := htmlesc.Escape(tc.input); got != tc.want {
				t.Errorf("Escape(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestEscapeConformance(t *testing.T) {
	for _, tc := range mailtest.LoadConformance(t).HTMLEscape {
		t.Run(tc.Input, func(t *testing.T) {
			if got := htmlesc.Escape(tc.Input); got != tc.Expected {
				t.Errorf("Escape(%q) = %q, want %q", tc.Input, got, tc.Expected)
			}
		})
	}
}
