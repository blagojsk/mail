package net.simonovski.mail.internal;

import static org.assertj.core.api.Assertions.assertThat;

import org.junit.jupiter.api.Test;

/** The escaping matrix RFC 8259 section 7 requires, checked one rule at a time. */
class JsonTest {

  @Test
  void quotesAreEscaped() {
    assertThat(Json.string("say \"hi\"")).isEqualTo("\"say \\\"hi\\\"\"");
  }

  @Test
  void backslashesAreEscaped() {
    assertThat(Json.string("a\\b")).isEqualTo("\"a\\\\b\"");
  }

  @Test
  void backspaceUsesTheShortEscape() {
    assertThat(Json.string("a\bb")).isEqualTo("\"a\\bb\"");
  }

  @Test
  void formFeedUsesTheShortEscape() {
    assertThat(Json.string("a\fb")).isEqualTo("\"a\\fb\"");
  }

  @Test
  void newlineUsesTheShortEscape() {
    assertThat(Json.string("a\nb")).isEqualTo("\"a\\nb\"");
  }

  @Test
  void carriageReturnUsesTheShortEscape() {
    assertThat(Json.string("a\rb")).isEqualTo("\"a\\rb\"");
  }

  @Test
  void tabUsesTheShortEscape() {
    assertThat(Json.string("a\tb")).isEqualTo("\"a\\tb\"");
  }

  @Test
  void otherControlCharactersUseUnicodeEscapes() {
    // 0x01 (SOH) has no short escape of its own, so it falls to the four-hex-digit Unicode
    // escape form -- lower-case, exactly as RFC 8259 section 7 spells it.
    assertThat(Json.string("a\u0001b")).isEqualTo("\"a\\u0001b\"");
  }

  @Test
  void theLastControlCharacterBelowSpaceIsAlsoEscaped() {
    // 0x1f is the highest code point the "< 0x20" rule still catches; 0x20 (space) must NOT be.
    assertThat(Json.string("\u001f")).isEqualTo("\"\\u001f\"");
  }

  @Test
  void spaceIsNotEscaped() {
    assertThat(Json.string("a b")).isEqualTo("\"a b\"");
  }

  @Test
  void nonAsciiPassesThroughLiterally() {
    final String cyrillic = "\u0417\u0434\u0440\u0430\u0432\u043e"; // "Zdravo" (hello), Macedonian
    assertThat(Json.string(cyrillic)).isEqualTo("\"" + cyrillic + "\"");
  }

  @Test
  void emptyStringRoundTrips() {
    assertThat(Json.string("")).isEqualTo("\"\"");
  }

  @Test
  void appendStringWritesToAnExistingBuffer() {
    final StringBuilder out = new StringBuilder("prefix:");
    Json.appendString(out, "value");
    assertThat(out.toString()).isEqualTo("prefix:\"value\"");
  }
}
