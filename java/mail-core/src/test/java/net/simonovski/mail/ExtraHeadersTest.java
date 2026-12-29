package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import org.junit.jupiter.api.Test;

class ExtraHeadersTest {

  private static final Mail PLAIN = Mail.of("to@example.com", "en", "t", Map.of());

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
