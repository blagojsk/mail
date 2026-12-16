package net.simonovski.mail;

import java.util.Objects;

/**
 * The address rule, in one place because {@link Mail} and {@link Sender} must enforce the same one.
 *
 * <p>Not public: it is a shared implementation detail of two records in this package, not something
 * a consumer calls. Duplicating it instead would leave two copies of a security check to keep in
 * step, and the copy that drifted would be the one nobody read.
 */
final class Addresses {

  private Addresses() {}

  /**
   * Rejects what cannot be an address rather than what merely looks unusual.
   *
   * <p>Narrow by intent — no attempt is made to decide whether an address is deliverable, which no
   * regular expression has ever settled — with ONE hard exception: a control character is refused
   * outright. Over SMTP a carriage return or line feed ends a header, so an address carrying one is
   * an injection of arbitrary headers (a second {@code Bcc:}, a forged {@code From:}) into a
   * message the recipient's server will believe.
   */
  static String address(final String value, final String field) {
    final String trimmed = noControlCharacters(value, field).trim();
    final int at = trimmed.indexOf('@');
    if (at <= 0 || at == trimmed.length() - 1 || trimmed.indexOf('@', at + 1) >= 0) {
      throw new IllegalArgumentException(
          field + " must be an email address of the form local@domain, was: " + trimmed);
    }
    return trimmed;
  }

  /**
   * The half of the address rule that also applies to anything else written into a header — a
   * display name, say, which is not an address but shares the header it travels in.
   */
  static String noControlCharacters(final String value, final String field) {
    final String text = requireText(value, field).trim();
    text.chars()
        .filter(Character::isISOControl)
        .findFirst()
        .ifPresent(
            c -> {
              throw new IllegalArgumentException(
                  field
                      + " must not contain control characters: "
                      + field
                      + " would inject a mail header");
            });
    return text;
  }

  static String requireText(final String value, final String field) {
    Objects.requireNonNull(value, field + " must not be null");
    if (value.isBlank()) {
      throw new IllegalArgumentException(field + " must not be blank");
    }
    return value;
  }
}
