package net.simonovski.mail.brevo;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatIllegalArgumentException;
import static org.assertj.core.api.Assertions.assertThatNullPointerException;

import java.net.URI;
import java.time.Duration;
import org.junit.jupiter.api.Test;

class BrevoConfigTest {

  @Test
  void ofTakesOnlyTheRequiredFields() {
    final BrevoConfig config = BrevoConfig.of("key", "sender@example.com");

    assertThat(config.apiKey()).isEqualTo("key");
    assertThat(config.senderEmail()).isEqualTo("sender@example.com");
    assertThat(config.senderName()).isNull();
    assertThat(config.replyTo()).isNull();
    assertThat(config.baseUri()).isEqualTo(BrevoConfig.DEFAULT_BASE_URI);
    assertThat(config.timeout()).isEqualTo(Duration.ofSeconds(10));
  }

  @Test
  void apiKeyMustNotBeNull() {
    assertThatNullPointerException()
        .isThrownBy(() -> BrevoConfig.of(null, "sender@example.com"))
        .withMessageContaining("apiKey");
  }

  @Test
  void apiKeyMustNotBeBlank() {
    assertThatIllegalArgumentException()
        .isThrownBy(() -> BrevoConfig.of("  ", "sender@example.com"))
        .withMessageContaining("apiKey");
  }

  @Test
  void senderEmailMustNotBeNull() {
    assertThatNullPointerException()
        .isThrownBy(() -> BrevoConfig.of("key", null))
        .withMessageContaining("senderEmail");
  }

  @Test
  void senderEmailMustNotBeBlank() {
    assertThatIllegalArgumentException()
        .isThrownBy(() -> BrevoConfig.of("key", " "))
        .withMessageContaining("senderEmail");
  }

  @Test
  void aBlankSenderNameNormalisesToNull() {
    final BrevoConfig config = BrevoConfig.of("key", "sender@example.com").withSenderName("   ");

    assertThat(config.senderName()).isNull();
  }

  @Test
  void aBlankReplyToNormalisesToNull() {
    final BrevoConfig config = BrevoConfig.of("key", "sender@example.com").withReplyTo("");

    assertThat(config.replyTo()).isNull();
  }

  @Test
  void aNullBaseUriFallsBackToTheDefault() {
    final BrevoConfig config = BrevoConfig.of("key", "sender@example.com").withBaseUri(null);

    assertThat(config.baseUri()).isEqualTo(BrevoConfig.DEFAULT_BASE_URI);
  }

  @Test
  void aNullTimeoutFallsBackToTenSeconds() {
    final BrevoConfig config = BrevoConfig.of("key", "sender@example.com").withTimeout(null);

    assertThat(config.timeout()).isEqualTo(Duration.ofSeconds(10));
  }

  @Test
  void aZeroTimeoutIsRejected() {
    assertThatIllegalArgumentException()
        .isThrownBy(() -> BrevoConfig.of("key", "sender@example.com").withTimeout(Duration.ZERO))
        .withMessageContaining("timeout");
  }

  @Test
  void aNegativeTimeoutIsRejected() {
    assertThatIllegalArgumentException()
        .isThrownBy(
            () -> BrevoConfig.of("key", "sender@example.com").withTimeout(Duration.ofSeconds(-1)))
        .withMessageContaining("timeout");
  }

  @Test
  void withersLeaveTheRestUnchanged() {
    final BrevoConfig base = BrevoConfig.of("key", "sender@example.com");
    final URI customUri = URI.create("https://proxy.example.com/v3");

    final BrevoConfig withSenderName = base.withSenderName("Sender");
    assertThat(withSenderName.senderName()).isEqualTo("Sender");
    assertThat(withSenderName.apiKey()).isEqualTo(base.apiKey());
    assertThat(withSenderName.senderEmail()).isEqualTo(base.senderEmail());

    final BrevoConfig withReplyTo = base.withReplyTo("reply@example.com");
    assertThat(withReplyTo.replyTo()).isEqualTo("reply@example.com");
    assertThat(withReplyTo.senderName()).isEqualTo(base.senderName());

    final BrevoConfig withBaseUri = base.withBaseUri(customUri);
    assertThat(withBaseUri.baseUri()).isEqualTo(customUri);
    assertThat(withBaseUri.timeout()).isEqualTo(base.timeout());

    final BrevoConfig withTimeout = base.withTimeout(Duration.ofSeconds(30));
    assertThat(withTimeout.timeout()).isEqualTo(Duration.ofSeconds(30));
    assertThat(withTimeout.baseUri()).isEqualTo(base.baseUri());
  }
}
