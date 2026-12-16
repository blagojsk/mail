package net.simonovski.mail.smtp;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.nio.charset.StandardCharsets;
import java.util.Map;
import java.util.Optional;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

/** The pieces of the Go message writer that the conformance cases do not reach one by one. */
class WireMessageTest {

  private static WireMessage.Address address(final String text) {
    return WireMessage.parseAddress(text, "field");
  }

  @Test
  void anAddressIsParsedWithOrWithoutAName() {
    assertThat(address("a@b.test")).isEqualTo(new WireMessage.Address("", "a@b.test"));
    assertThat(address("Ana <a@b.test>")).isEqualTo(new WireMessage.Address("Ana", "a@b.test"));
    assertThat(address("\"Smith, \\\"Jo\\\"\" <a@b.test>").name()).isEqualTo("Smith, \"Jo\"");
    assertThat(address("<a@b.test>").name()).isEmpty();
  }

  @Test
  void aListSplitsOutsideQuotesOnly() {
    assertThat(WireMessage.parseAddressList("\"A, B\" <a@x.test>, c@x.test", "field"))
        .containsExactly(
            new WireMessage.Address("A, B", "a@x.test"), new WireMessage.Address("", "c@x.test"));
  }

  @ParameterizedTest
  @ValueSource(
      strings = {
        "",
        "no-at-sign",
        "@b.test",
        "a@",
        "a b@c.test",
        "Ana <a@b.test",
        "Ana <a@b.test> junk",
        "Ana \"bad <a@b.test>",
        "a@b.test, ",
        "a,b@c.test"
      })
  void aMalformedAddressIsRefused(final String text) {
    assertThatThrownBy(() -> WireMessage.parseAddressList(text, "field"))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  void aSingleAddressFieldRefusesAList() {
    assertThatThrownBy(() -> address("a@x.test, b@x.test"))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("single address");
  }

  @Test
  void anAsciiNameIsQuotedAndAnUnusualLocalPartIsQuotedToo() {
    assertThat(WireMessage.format(new WireMessage.Address("Ana", "a@b.test")))
        .isEqualTo("\"Ana\" <a@b.test>");
    assertThat(WireMessage.format(new WireMessage.Address("A\\\"B", "first.last@b.test")))
        .isEqualTo("\"A\\\\\\\"B\" <first.last@b.test>");
    assertThat(WireMessage.format(new WireMessage.Address("Ana", "a..b@c.test")))
        .isEqualTo("\"Ana\" <\"a..b\"@c.test>");
    assertThat(WireMessage.format(new WireMessage.Address("Ana", ".a@c.test")))
        .isEqualTo("\"Ana\" <\".a\"@c.test>");
    assertThat(WireMessage.format(new WireMessage.Address("Ana", "a.@c.test")))
        .isEqualTo("\"Ana\" <\"a.\"@c.test>");
    assertThat(WireMessage.format(new WireMessage.Address("Ana", "a b@c.test")))
        .isEqualTo("\"Ana\" <\"a b\"@c.test>");
    assertThat(WireMessage.format(new WireMessage.Address("", "a@b.test"))).isEqualTo("a@b.test");
  }

  @Test
  void aTabAndAControlCharacterInAQuotedNameAreHandledLikeNetMail() {
    assertThat(WireMessage.format(new WireMessage.Address("a\tb", "x@y.test")))
        .isEqualTo("\"a\tb\" <x@y.test>");
    assertThat(WireMessage.format(new WireMessage.Address("a\u0001b", "x@y.test")))
        .startsWith("=?UTF-8?");
  }

  @Test
  void aNonAsciiNameIsAnEncodedWord() {
    assertThat(WireMessage.format(new WireMessage.Address("Ана", "a@b.test")))
        .isEqualTo("=?UTF-8?b?0JDQvdCw?= <a@b.test>");
    assertThat(WireMessage.format(new WireMessage.Address("Café au lait", "a@b.test")))
        .isEqualTo("=?UTF-8?q?Caf=C3=A9_au_lait?= <a@b.test>");
  }

  @Test
  void aLongQEncodedSubjectIsSplitIntoWordsOfAtMostSeventyFiveCharacters() {
    final String encoded = WireMessage.encodeHeaderText("café ".repeat(30));
    for (final String word : encoded.split(" ")) {
      assertThat(word.length()).isLessThanOrEqualTo(75);
    }
    assertThat(encoded).startsWith("=?UTF-8?q?").contains("?= =?UTF-8?q?");
  }

  @Test
  void aLongBEncodedSubjectNeverSplitsACharacter() {
    final String encoded = WireMessage.encodeHeaderText("😀".repeat(40));
    assertThat(encoded).contains("?= =?UTF-8?b?");
    for (final String word : encoded.split(" ")) {
      final String payload = word.substring("=?UTF-8?b?".length(), word.length() - 2);
      final byte[] decoded = java.util.Base64.getDecoder().decode(payload);
      assertThat(new String(decoded, StandardCharsets.UTF_8)).doesNotContain("�");
    }
  }

  @Test
  void aTabStaysUnencodedInAHeaderButAControlCharacterIsEncoded() {
    assertThat(WireMessage.encodeHeaderText("a\tb")).isEqualTo("a\tb");
    assertThat(WireMessage.encodeHeaderText("a\u0001b")).startsWith("=?UTF-8?q?");
  }

  @Test
  void foldingBreaksAtSeventySixColumnsAndKeepsAnEncodersBreak() {
    final String folded = WireMessage.fold("Subject", "word ".repeat(30).trim());
    for (final String line : folded.split("\r\n")) {
      assertThat(line.length()).isLessThanOrEqualTo(76);
    }
    assertThat(WireMessage.fold("X", "a\r\n b")).isEqualTo("X: a\r\n b");
    assertThat(WireMessage.fold("X", "")).isEqualTo("X: ");
  }

  @Test
  void theEnvelopeAddressIsTheBareAddressOrTheRawTextWhenItDoesNotParse() {
    assertThat(WireMessage.envelopeAddress("Acme <a@b.test>")).isEqualTo("a@b.test");
    assertThat(WireMessage.envelopeAddress("garbage")).isEqualTo("garbage");
  }

  @Test
  void wrappedBase64BreaksAtSeventySixAndAlwaysEndsWithACrlf() {
    final String wrapped =
        new String(WireMessage.wrapBase64(new byte[100]), StandardCharsets.US_ASCII);
    assertThat(wrapped.split("\r\n")[0]).hasSize(76);
    assertThat(wrapped).endsWith("\r\n");
    assertThat(new String(WireMessage.wrapBase64(new byte[57]), StandardCharsets.US_ASCII))
        .hasSize(76 + 2);
  }

  @Test
  void quotedPrintableMatchesGoOnTheEdges() {
    assertThat(qp("a=b")).isEqualTo("a=3Db");
    assertThat(qp("trailing \r\nx")).isEqualTo("trailing=20\r\nx");
    assertThat(qp("tab\t\r\nx")).isEqualTo("tab=09\r\nx");
    assertThat(qp("lone\rcr\nlf")).isEqualTo("lone\r\ncr\r\nlf");
    assertThat(qp("x".repeat(80))).isEqualTo("x".repeat(75) + "=\r\n" + "x".repeat(5));
    assertThat(qp("é".repeat(30))).contains("=\r\n").doesNotContain("é");
    assertThat(qp("ends with space ")).isEqualTo("ends with space=20");
  }

  private static String qp(final String text) {
    return new String(
        QuotedPrintable.encode(text.getBytes(StandardCharsets.UTF_8)), StandardCharsets.US_ASCII);
  }

  @Test
  void aMediaTypeParsesAndFormatsLikeGo() {
    final Optional<MediaType.Parsed> parsed =
        MediaType.parse("Text/Plain; Charset=\"utf-8\"; format=flowed;");
    assertThat(parsed).isPresent();
    assertThat(parsed.get().type()).isEqualTo("text/plain");
    assertThat(parsed.get().params())
        .containsEntry("charset", "utf-8")
        .containsEntry("format", "flowed");
    assertThat(MediaType.format("text/plain", parsed.get().params()))
        .isEqualTo("text/plain; charset=utf-8; format=flowed");
  }

  @Test
  void aQuotedParameterKeepsItsEscapes() {
    final MediaType.Parsed parsed =
        MediaType.parse("application/x-a; name=\"a \\\"b\\\" c\"").orElseThrow();
    assertThat(parsed.params()).containsEntry("name", "a \"b\" c");
    assertThat(MediaType.format(parsed.type(), parsed.params()))
        .isEqualTo("application/x-a; name=\"a \\\"b\\\" c\"");
  }

  @ParameterizedTest
  @ValueSource(
      strings = {
        "",
        "text/",
        "/plain",
        "not a type",
        "text/plain; charset",
        "text/plain; =x",
        "text/plain; a*b=c",
        "text/plain; a=\"unterminated",
        "text/plain; a=b c",
        "text/plain; a=b; a=c",
        "text/plain; a=\"b\" junk",
        "text/plain; a=b/c"
      })
  void aMediaTypeGoWouldRefuseIsNotParsed(final String value) {
    assertThat(MediaType.parse(value)).isEmpty();
  }

  @Test
  void aRepeatedEqualParameterIsAllowed() {
    assertThat(MediaType.parse("text/plain; a=b; a=b")).isPresent();
  }

  @Test
  void aTypeWithoutASubtypeIsAToken() {
    assertThat(MediaType.parse("message")).isPresent();
    assertThat(MediaType.format("message", Map.of())).isEqualTo("message");
  }

  @Test
  void formattingRefusesWhatIsNotAToken() {
    assertThat(MediaType.format("bad type", Map.of())).isEmpty();
    assertThat(MediaType.format("a/b c", Map.of())).isEmpty();
    assertThat(MediaType.format("a b/c", Map.of())).isEmpty();
    assertThat(MediaType.format("a/b", Map.of("bad key", "v"))).isEmpty();
  }

  @Test
  void aNonAsciiOrAwkwardParameterIsEncodedPerRfc2231() {
    assertThat(MediaType.format("attachment", Map.of("filename", "ж a%*'.pdf")))
        .isEqualTo("attachment; filename*=utf-8''%D0%B6%20a%25%2A%27.pdf");
    assertThat(MediaType.format("attachment", Map.of("filename", "a b.pdf")))
        .isEqualTo("attachment; filename=\"a b.pdf\"");
  }
}
