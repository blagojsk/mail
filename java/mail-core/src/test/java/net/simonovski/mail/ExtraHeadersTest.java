package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.stream.Stream;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.MethodSource;

class ExtraHeadersTest {

  private static final Mail PLAIN = Mail.of("to@example.com", "en", "t", Map.of());

  static Stream<Arguments> refused() {
    return Stream.of(
        Arguments.of("blank name", "", "v"),
        Arguments.of("space in name", "X Y", "v"),
        Arguments.of("colon in name", "X:", "v"),
        Arguments.of("control in name", "X\r\nBcc", "v"),
        Arguments.of("non-ASCII name", "X-é", "v"),
        Arguments.of("blank value", "X-A", "   "),
        Arguments.of("empty value", "X-A", ""),
        Arguments.of("CRLF injection", "X-A", "v\r\nBcc: x@evil.example"),
        Arguments.of("body injection", "X-A", "v\r\n\r\nbody"),
        Arguments.of("bare LF", "X-A", "a\nb"),
        Arguments.of("bare CR", "X-A", "a\rb"),
        Arguments.of("tab", "X-A", "a\tb"),
        Arguments.of("NUL", "X-A", "a\u0000b"),
        Arguments.of("DEL", "X-A", "a\u007fb"),
        Arguments.of("non-ASCII value", "X-A", "é"),
        Arguments.of("From", "From", "a@b.test"),
        Arguments.of("To", "tO", "a@b.test"),
        Arguments.of("Cc", "CC", "a@b.test"),
        Arguments.of("Bcc", "bcc", "a@b.test"),
        Arguments.of("Sender", "Sender", "a@b.test"),
        Arguments.of("Reply-To", "reply-to", "a@b.test"),
        Arguments.of("Subject", "SUBJECT", "s"),
        Arguments.of("Date", "Date", "d"),
        Arguments.of("Message-ID", "message-id", "<a@b>"),
        Arguments.of("MIME-Version", "mime-version", "1.0"),
        Arguments.of("Content-Type", "Content-Type", "text/html"),
        Arguments.of("any Content-*", "content-x", "v"),
        Arguments.of("a word too long to fold", "X-A", "a".repeat(998)),
        Arguments.of("spaces too long to fold", "X-A", "a" + " ".repeat(998) + "b"),
        Arguments.of("trailing spaces do not fold", "X-A", "a" + " ".repeat(997)),
        Arguments.of("name too long for a line", "N".repeat(998), "v"));
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("refused")
  void aHeaderThatMayNotBeSetIsRefused(final String label, final String name, final String value) {
    assertThatThrownBy(() -> PLAIN.withHeaders(Map.of(name, value)))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  void aHeaderAtTheLineLimitIsAccepted() {
    for (final Map<String, String> headers :
        List.of(
            Map.of("X-A", "a".repeat(997)),
            Map.of("X-A", "word " + "a".repeat(997)),
            Map.of("N".repeat(997), "v"),
            Map.of("!#$%&'*+-.^_`{|}~", "v"),
            Map.of("Contents", "v"))) {
      assertThat(PLAIN.withHeaders(headers).headers()).isEqualTo(headers);
    }
  }

  @Test
  void aNameRepeatedIgnoringCaseIsRefused() {
    assertThatThrownBy(() -> PLAIN.withHeaders(Map.of("X-A", "1", "x-a", "2")))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("repeated");
  }

  @Test
  void aNullMapNameOrValueIsRefused() {
    final Map<String, String> nullName = new HashMap<>();
    nullName.put(null, "v");
    final Map<String, String> nullValue = new HashMap<>();
    nullValue.put("X-A", null);
    assertThatThrownBy(() -> PLAIN.withHeaders(null)).isInstanceOf(NullPointerException.class);
    assertThatThrownBy(() -> PLAIN.withHeaders(nullName)).isInstanceOf(NullPointerException.class);
    assertThatThrownBy(() -> PLAIN.withHeaders(nullValue)).isInstanceOf(NullPointerException.class);
  }

  @Test
  void headersKeepTheirOrderAreCopiedAndReachTheRecording() {
    assertThat(PLAIN.hasHeaders()).isFalse();
    assertThat(PLAIN.headers()).isEmpty();
    final Map<String, String> given = new LinkedHashMap<>();
    given.put("X-B", "2");
    given.put("X-A", "1");
    final Mail mail =
        PLAIN.withHeaders(given).withReplyTo("r@example.com").withAttachments(List.of());
    given.put("X-C", "3");
    assertThat(mail.hasHeaders()).isTrue();
    assertThat(mail.withSender(Sender.of("s@example.com", null)).headers().keySet())
        .containsExactly("X-B", "X-A");
    assertThatThrownBy(() -> mail.headers().put("X-D", "4"))
        .isInstanceOf(UnsupportedOperationException.class);

    final RecordingMailer mailer =
        new RecordingMailer(
            new TemplateRenderer((id, locale) -> Optional.of(new MailTemplate("s", "b"))));
    mailer.send(mail);
    final RecordedMail recorded = mailer.last().orElseThrow();
    assertThat(recorded.rendered().hasHeaders()).isTrue();
    assertThat(recorded.headers().keySet()).containsExactly("X-B", "X-A");
  }

  @Test
  void theOlderConstructorsStillCompileAndCarryNoHeaders() {
    assertThat(new Mail("to@example.com", "en", "t", Map.of(), null).headers()).isEmpty();
    assertThat(new Mail("to@example.com", "en", "t", Map.of(), null, List.of(), null).headers())
        .isEmpty();
    assertThat(new RenderedMail("to@example.com", "s", "b", null, null, null, List.of()).headers())
        .isEmpty();
  }
}
