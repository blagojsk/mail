package net.simonovski.mail.resend;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatIllegalArgumentException;
import static org.assertj.core.api.Assertions.assertThatNullPointerException;

import java.net.URI;
import java.time.Duration;
import org.junit.jupiter.api.Test;

class ResendConfigTest {

  @Test
  void ofTakesOnlyTheRequiredFields() {
    final ResendConfig config = ResendConfig.of("key", "sender@example.com");

    assertThat(config.apiKey()).isEqualTo("key");
    assertThat(config.senderEmail()).isEqualTo("sender@example.com");
    assertThat(config.senderName()).isNull();
    assertThat(config.replyTo()).isNull();
    assertThat(config.baseUri()).isEqualTo(ResendConfig.DEFAULT_BASE_URI);
    assertThat(config.timeout()).isEqualTo(Duration.ofSeconds(10));
  }

  @Test
  void apiKeyMustNotBeNull() {
    assertThatNullPointerException()
        .isThrownBy(() -> ResendConfig.of(null, "sender@example.com"))
        .withMessageContaining("apiKey");
  }

  @Test
  void apiKeyMustNotBeBlank() {
    assertThatIllegalArgumentException()
        .isThrownBy(() -> ResendConfig.of("  ", "sender@example.com"))
        .withMessageContaining("apiKey");
  }

  @Test
  void senderEmailMustNotBeNull() {
    assertThatNullPointerException()
        .isThrownBy(() -> ResendConfig.of("key", null))
        .withMessageContaining("senderEmail");
  }

  @Test
  void senderEmailMustNotBeBlank() {
    assertThatIllegalArgumentException()
        .isThrownBy(() -> ResendConfig.of("key", " "))
        .withMessageContaining("senderEmail");
  }

  @Test
  void aBlankSenderNameNormalisesToNull() {
    final ResendConfig config = ResendConfig.of("key", "sender@example.com").withSenderName("   ");

    assertThat(config.senderName()).isNull();
  }

  @Test
  void aBlankReplyToNormalisesToNull() {
    final ResendConfig config = ResendConfig.of("key", "sender@example.com").withReplyTo("");

    assertThat(config.replyTo()).isNull();
  }

  @Test
  void aNullBaseUriFallsBackToTheDefault() {
    final ResendConfig config = ResendConfig.of("key", "sender@example.com").withBaseUri(null);

    assertThat(config.baseUri()).isEqualTo(ResendConfig.DEFAULT_BASE_URI);
  }

  @Test
  void aNullTimeoutFallsBackToTenSeconds() {
    final ResendConfig config = ResendConfig.of("key", "sender@example.com").withTimeout(null);

    assertThat(config.timeout()).isEqualTo(Duration.ofSeconds(10));
  }

  @Test
  void aZeroTimeoutIsRejected() {
    assertThatIllegalArgumentException()
        .isThrownBy(() -> ResendConfig.of("key", "sender@example.com").withTimeout(Duration.ZERO))
        .withMessageContaining("timeout");
  }

  @Test
  void aNegativeTimeoutIsRejected() {
    assertThatIllegalArgumentException()
        .isThrownBy(
            () -> ResendConfig.of("key", "sender@example.com").withTimeout(Duration.ofSeconds(-1)))
        .withMessageContaining("timeout");
  }

  @Test
  void withersLeaveTheRestUnchanged() {
    final ResendConfig base = ResendConfig.of("key", "sender@example.com");
    final URI customUri = URI.create("https://proxy.example.com");

    final ResendConfig withSenderName = base.withSenderName("Sender");
    assertThat(withSenderName.senderName()).isEqualTo("Sender");
    assertThat(withSenderName.apiKey()).isEqualTo(base.apiKey());
    assertThat(withSenderName.senderEmail()).isEqualTo(base.senderEmail());

    final ResendConfig withReplyTo = base.withReplyTo("reply@example.com");
    assertThat(withReplyTo.replyTo()).isEqualTo("reply@example.com");
    assertThat(withReplyTo.senderName()).isEqualTo(base.senderName());

    final ResendConfig withBaseUri = base.withBaseUri(customUri);
    assertThat(withBaseUri.baseUri()).isEqualTo(customUri);
    assertThat(withBaseUri.timeout()).isEqualTo(base.timeout());

    final ResendConfig withTimeout = base.withTimeout(Duration.ofSeconds(30));
    assertThat(withTimeout.timeout()).isEqualTo(Duration.ofSeconds(30));
    assertThat(withTimeout.baseUri()).isEqualTo(base.baseUri());
  }
}
