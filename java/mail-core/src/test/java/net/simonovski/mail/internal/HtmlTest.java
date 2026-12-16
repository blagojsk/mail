package net.simonovski.mail.internal;

import static org.assertj.core.api.Assertions.assertThat;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

/** The five characters that separate a value from the markup around it, one rule at a time. */
class HtmlTest {

  @Test
  void ampersandBecomesAnEntity() {
    assertThat(Html.escape("Smith & Sons")).isEqualTo("Smith &amp; Sons");
  }

  @Test
  void lessThanBecomesAnEntity() {
    assertThat(Html.escape("a < b")).isEqualTo("a &lt; b");
  }

  @Test
  void greaterThanBecomesAnEntity() {
    assertThat(Html.escape("a > b")).isEqualTo("a &gt; b");
  }

  @Test
  void doubleQuoteBecomesAnEntity() {
    assertThat(Html.escape("say \"hi\"")).isEqualTo("say &quot;hi&quot;");
  }

  @Test
  @DisplayName("the apostrophe uses the numeric entity, which every HTML client resolves")
  void apostropheBecomesTheNumericEntity() {
    assertThat(Html.escape("it's")).isEqualTo("it&#39;s");
  }

  @Test
  @DisplayName(
      "the ampersand is escaped first, so the entities written after it are not re-escaped")
  void escapesAreNotDoubleEscaped() {
    assertThat(Html.escape("<a>&amp;</a>")).isEqualTo("&lt;a&gt;&amp;amp;&lt;/a&gt;");
  }

  @Test
  void aTagIsNeutralisedEntirely() {
    assertThat(Html.escape("<script>alert('x')</script>"))
        .isEqualTo("&lt;script&gt;alert(&#39;x&#39;)&lt;/script&gt;");
  }

  @Test
  void textWithNothingToEscapeIsUnchanged() {
    assertThat(Html.escape("Здраво, Ана")).isEqualTo("Здраво, Ана");
  }

  @Test
  void theEmptyStringStaysEmpty() {
    assertThat(Html.escape("")).isEmpty();
  }
}
