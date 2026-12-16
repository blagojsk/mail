package net.simonovski.mail.smtp;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.time.Duration;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class SmtpConfigTest {

  @Test
  void ofBuildsAnUnauthenticatedConfigOnTheDefaultTimeoutWithStartTlsOn() {
    final SmtpConfig config = SmtpConfig.of("smtp.example.com", 587, "noreply@example.com");

    assertThat(config.host()).isEqualTo("smtp.example.com");
    assertThat(config.port()).isEqualTo(587);
    assertThat(config.from()).isEqualTo("noreply@example.com");
    assertThat(config.username()).isNull();
    assertThat(config.password()).isNull();
    assertThat(config.replyTo()).isNull();
    assertThat(config.startTls()).isTrue();
    assertThat(config.startTlsRequired()).isFalse();
    assertThat(config.timeout()).isEqualTo(Duration.ofSeconds(10));
    assertThat(config.hasCredentials()).isFalse();
  }

  @Test
  @DisplayName("the pre-startTlsRequired constructor still compiles and still means opportunistic")
  void theEightArgumentConstructorLeavesStartTlsUnrequired() {
    final SmtpConfig config =
        new SmtpConfig("host", 25, null, null, "from@example.com", null, true, null);

    assertThat(config.startTls()).isTrue();
    assertThat(config.startTlsRequired()).isFalse();
  }

  @Test
  void withStartTlsRequiredReplacesThatFlagOnly() {
    final SmtpConfig config = SmtpConfig.of("host", 25, "from@example.com");

    final SmtpConfig required = config.withStartTlsRequired(true);

    assertThat(required.startTlsRequired()).isTrue();
    assertThat(required.startTls()).isTrue();
    assertThat(required.host()).isEqualTo(config.host());
  }

  @Test
  @DisplayName(
      "requiring STARTTLS without enabling it is refused, not quietly ignored as jakarta.mail would")
  void requiringStartTlsWithoutEnablingItIsRejected() {
    assertThatThrownBy(
            () ->
                SmtpConfig.of("host", 25, "from@example.com")
                    .withStartTls(false)
                    .withStartTlsRequired(true))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("startTlsRequired");
  }

  @Test
  void startTlsOffWithoutRequiringItIsFine() {
    final SmtpConfig config = SmtpConfig.of("host", 25, "from@example.com").withStartTls(false);

    assertThat(config.startTls()).isFalse();
    assertThat(config.startTlsRequired()).isFalse();
  }

  @Test
  void nullTimeoutDefaultsToTenSeconds() {
    final SmtpConfig config =
        new SmtpConfig("host", 25, null, null, "from@example.com", null, true, null);

    assertThat(config.timeout()).isEqualTo(Duration.ofSeconds(10));
  }

  @ParameterizedTest
  @ValueSource(strings = {"", "   "})
  void blankHostIsRejected(final String host) {
    assertThatThrownBy(
            () -> new SmtpConfig(host, 25, null, null, "from@example.com", null, true, null))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("host");
  }

  @Test
  void nullHostIsRejected() {
    assertThatThrownBy(
            () -> new SmtpConfig(null, 25, null, null, "from@example.com", null, true, null))
        .isInstanceOf(NullPointerException.class)
        .hasMessageContaining("host");
  }

  @ParameterizedTest
  @ValueSource(strings = {"", "   "})
  void blankFromIsRejected(final String from) {
    assertThatThrownBy(() -> new SmtpConfig("host", 25, null, null, from, null, true, null))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("from");
  }

  @Test
  void nullFromIsRejected() {
    assertThatThrownBy(() -> new SmtpConfig("host", 25, null, null, null, null, true, null))
        .isInstanceOf(NullPointerException.class)
        .hasMessageContaining("from");
  }

  @ParameterizedTest
  @ValueSource(ints = {0, -1, 65536, 100_000})
  void portOutsideValidRangeIsRejected(final int port) {
    assertThatThrownBy(
            () -> new SmtpConfig("host", port, null, null, "from@example.com", null, true, null))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("port");
  }

  @ParameterizedTest
  @ValueSource(ints = {1, 25, 587, 65535})
  void portAtTheEdgesOfTheValidRangeIsAccepted(final int port) {
    final SmtpConfig config =
        new SmtpConfig("host", port, null, null, "from@example.com", null, true, null);

    assertThat(config.port()).isEqualTo(port);
  }

  @Test
  void blankUsernamePasswordAndReplyToNormaliseToNull() {
    final SmtpConfig config =
        new SmtpConfig("host", 25, "  ", " ", "from@example.com", "\t", true, null);

    assertThat(config.username()).isNull();
    assertThat(config.password()).isNull();
    assertThat(config.replyTo()).isNull();
    assertThat(config.hasCredentials()).isFalse();
  }

  @Test
  void aNonBlankUsernameMakesHasCredentialsTrue() {
    final SmtpConfig config =
        new SmtpConfig("host", 25, "user", "secret", "from@example.com", null, true, null);

    assertThat(config.hasCredentials()).isTrue();
  }

  @Test
  void zeroTimeoutIsRejected() {
    assertThatThrownBy(
            () ->
                new SmtpConfig(
                    "host", 25, null, null, "from@example.com", null, true, Duration.ZERO))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("timeout");
  }

  @Test
  void negativeTimeoutIsRejected() {
    assertThatThrownBy(
            () ->
                new SmtpConfig(
                    "host", 25, null, null, "from@example.com", null, true, Duration.ofSeconds(-1)))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("timeout");
  }

  @Test
  void withCredentialsReplacesUsernameAndPasswordOnly() {
    final SmtpConfig config = SmtpConfig.of("host", 25, "from@example.com");

    final SmtpConfig withCredentials = config.withCredentials("user", "secret");

    assertThat(withCredentials.username()).isEqualTo("user");
    assertThat(withCredentials.password()).isEqualTo("secret");
    assertThat(withCredentials.host()).isEqualTo(config.host());
    assertThat(withCredentials.port()).isEqualTo(config.port());
    assertThat(withCredentials.from()).isEqualTo(config.from());
    assertThat(withCredentials.hasCredentials()).isTrue();
  }

  @Test
  void withReplyToReplacesReplyToOnly() {
    final SmtpConfig config = SmtpConfig.of("host", 25, "from@example.com");

    final SmtpConfig withReplyTo = config.withReplyTo("support@example.com");

    assertThat(withReplyTo.replyTo()).isEqualTo("support@example.com");
    assertThat(withReplyTo.host()).isEqualTo(config.host());
  }

  @Test
  void withStartTlsReplacesStartTlsOnly() {
    final SmtpConfig config = SmtpConfig.of("host", 25, "from@example.com");

    final SmtpConfig withStartTlsDisabled = config.withStartTls(false);

    assertThat(withStartTlsDisabled.startTls()).isFalse();
    assertThat(withStartTlsDisabled.host()).isEqualTo(config.host());
  }

  @Test
  void withTimeoutReplacesTimeoutOnly() {
    final SmtpConfig config = SmtpConfig.of("host", 25, "from@example.com");

    final SmtpConfig withTimeout = config.withTimeout(Duration.ofSeconds(30));

    assertThat(withTimeout.timeout()).isEqualTo(Duration.ofSeconds(30));
    assertThat(withTimeout.host()).isEqualTo(config.host());
  }

  @Test
  void toStringNeverContainsTheUsernameOrPassword() {
    final SmtpConfig config =
        new SmtpConfig(
            "smtp.example.com",
            587,
            "very-secret-user",
            "very-secret-password",
            "from@example.com",
            null,
            true,
            null);

    final String rendered = config.toString();

    assertThat(rendered).doesNotContain("very-secret-user").doesNotContain("very-secret-password");
    assertThat(rendered).contains("smtp.example.com").contains("587").contains("****");
    assertThat(rendered).contains("startTlsRequired=false");
  }

  @Test
  void toStringRendersNullUsernameAndPasswordAsNullNotAsAMask() {
    final SmtpConfig config = SmtpConfig.of("smtp.example.com", 587, "from@example.com");

    final String rendered = config.toString();

    assertThat(rendered).contains("username=null").contains("password=null");
  }
}
