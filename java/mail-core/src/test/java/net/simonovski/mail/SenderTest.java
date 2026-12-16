package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class SenderTest {

  @Test
  void anAddressAloneHasNoName() {
    final Sender sender = Sender.of("noreply@example.com");

    assertThat(sender.email()).isEqualTo("noreply@example.com");
    assertThat(sender.name()).isNull();
    assertThat(sender.hasName()).isFalse();
  }

  @Test
  void anAddressAndANameKeepBoth() {
    final Sender sender = Sender.of("noreply@example.com", "Example Ltd");

    assertThat(sender.email()).isEqualTo("noreply@example.com");
    assertThat(sender.name()).isEqualTo("Example Ltd");
    assertThat(sender.hasName()).isTrue();
  }

  @Test
  void aBlankNameNormalisesToNone() {
    assertThat(new Sender("noreply@example.com", "   ").name()).isNull();
  }

  @Test
  void theAddressIsTrimmed() {
    assertThat(new Sender("  noreply@example.com  ", null).email())
        .isEqualTo("noreply@example.com");
  }

  @Test
  void nullEmailIsRejected() {
    assertThatThrownBy(() -> new Sender(null, "Example Ltd"))
        .isInstanceOf(NullPointerException.class)
        .hasMessageContaining("sender email");
  }

  @ParameterizedTest
  @ValueSource(strings = {"", "   ", "no-at-sign", "@leading", "trailing@", "two@at@signs"})
  void anAddressThatCannotBeOneIsRejected(final String email) {
    assertThatThrownBy(() -> new Sender(email, null)).isInstanceOf(IllegalArgumentException.class);
  }

  @ParameterizedTest
  @DisplayName("the same CR/LF refusal a recipient gets — a From header is a header too")
  @ValueSource(
      strings = {
        "noreply@example.com\r\nBcc: attacker@evil.com",
        "nore\nply@example.com",
        // Embedded, not at an edge, so trim() cannot strip it before the check runs.
        "nore\u0007ply@example.com"
      })
  void controlCharactersInTheAddressAreRejected(final String email) {
    assertThatThrownBy(() -> new Sender(email, null))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("sender email");
  }

  @ParameterizedTest
  @DisplayName("and in the display name, which travels in the same header")
  @ValueSource(strings = {"Example\r\nBcc: attacker@evil.com", "Exa\nmple", "Exa\u0007mple"})
  void controlCharactersInTheNameAreRejected(final String name) {
    assertThatThrownBy(() -> new Sender("noreply@example.com", name))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("sender name");
  }

  @Test
  void aNonAsciiDisplayNameIsAccepted() {
    assertThat(Sender.of("noreply@example.com", "Акме").name()).isEqualTo("Акме");
  }
}
