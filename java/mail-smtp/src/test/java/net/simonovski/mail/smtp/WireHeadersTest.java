package net.simonovski.mail.smtp;

import static org.assertj.core.api.Assertions.assertThat;

import java.nio.charset.StandardCharsets;
import java.time.ZonedDateTime;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import net.simonovski.mail.Mail;
import net.simonovski.mail.MailTemplate;
import net.simonovski.mail.TemplateRenderer;
import org.junit.jupiter.api.Test;

class WireHeadersTest {

  private static List<String> lines(final Map<String, String> headers) {
    final TemplateRenderer renderer =
        new TemplateRenderer((id, locale) -> Optional.of(new MailTemplate("Hi", "Body")));
    final Mail mail = Mail.of("to@example.com", "en", "t", Map.of()).withHeaders(headers);
    final byte[] data =
        WireMessage.build(renderer.render(mail), "from@example.com", null, ZonedDateTime.now());
    return Arrays.asList(new String(data, StandardCharsets.US_ASCII).split("\r\n", -1));
  }

  /** The header lines between MIME-Version and Content-Type. */
  private static List<String> extra(final String value) {
    final List<String> all = lines(Map.of("X-A", value));
    return all.subList(
        all.indexOf("MIME-Version: 1.0") + 1,
        all.indexOf("Content-Type: text/plain; charset=UTF-8"));
  }

  @Test
  void noHeadersLeavesTheMessageUnchanged() {
    final List<String> all = lines(Map.of());
    assertThat(all).hasSize(10);
    assertThat(all.subList(0, 3))
        .containsExactly("From: from@example.com", "To: to@example.com", "Subject: Hi");
    assertThat(all.subList(5, 10))
        .containsExactly(
            "MIME-Version: 1.0",
            "Content-Type: text/plain; charset=UTF-8",
            "Content-Transfer-Encoding: 7bit",
            "",
            "Body");
  }

  @Test
  void aLongHeaderIsFoldedOnlyAtWhitespace() {
    final String url = "<https://example.com/unsubscribe?token=" + "a1B2".repeat(60) + ">";
    final String words = "word ".repeat(30).trim();
    final String spaced = "x".repeat(70) + "     " + "y".repeat(70) + "  ";
    final String longest = "z".repeat(997);
    assertThat(extra(url)).containsExactly("X-A:", " " + url);
    assertThat(extra(words))
        .containsExactly("X-A:" + " word".repeat(14), " word".repeat(15), " word");
    assertThat(extra(spaced))
        .containsExactly("X-A: " + "x".repeat(70), "     " + "y".repeat(70) + "  ");
    assertThat(extra(longest)).containsExactly("X-A:", " " + longest);
    for (final String value : List.of(url, words, spaced, longest)) {
      assertThat(String.join("", extra(value))).isEqualTo("X-A: " + value);
    }
  }
}
