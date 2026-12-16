package net.simonovski.mail.smtp;

import java.time.Duration;
import java.util.Objects;

/**
 * Connection details for one SMTP server: where to connect, how to authenticate (if at all), and
 * what every message sent through it says it is from.
 *
 * <p>Immutable, and meant to be built once and handed to a single {@link SmtpMailer} — see that
 * class for why a {@code jakarta.mail.Session} is built from this once and held rather than rebuilt
 * per send.
 *
 * @param host the SMTP server's hostname or address
 * @param port the SMTP server's port, 1-65535
 * @param username the SMTP username, or {@code null} for no authentication; a blank string
 *     normalises to {@code null}
 * @param password the SMTP password, paired with {@code username}; a blank string normalises to
 *     {@code null} — see below for why it never appears in {@link #toString()}
 * @param from the {@code From} address for every message this config sends; required
 * @param replyTo the default Reply-To address, or {@code null} for none; a blank string normalises
 *     to {@code null}. A message's own Reply-To is the more specific statement and overrides this
 *     one — see {@link SmtpMailer}
 * @param startTls whether to request a STARTTLS upgrade at all
 * @param startTlsRequired whether a server that does not offer STARTTLS is refused rather than
 *     spoken to in the clear; {@code false} keeps the opportunistic behaviour
 * @param timeout the connect/read/write timeout, applied to all three; {@code null} defaults to 10
 *     seconds, and whatever value results must be positive
 */
public record SmtpConfig(
    String host,
    int port,
    String username,
    String password,
    String from,
    String replyTo,
    boolean startTls,
    boolean startTlsRequired,
    Duration timeout) {

  private static final Duration DEFAULT_TIMEOUT = Duration.ofSeconds(10);

  public SmtpConfig {
    host = requireText(host, "host");
    from = requireText(from, "from");
    if (port < 1 || port > 65535) {
      throw new IllegalArgumentException("port must be between 1 and 65535, was: " + port);
    }
    // jakarta.mail reads `starttls.required` only when `starttls.enable` is true, so the
    // combination below would ask for a guarantee and silently get nothing — the one shape of
    // this pair that a reader could mistake for transport security. Refused rather than
    // normalised: which of the two flags the caller meant is not this record's to guess.
    if (startTlsRequired && !startTls) {
      throw new IllegalArgumentException(
          "startTlsRequired needs startTls: requiring STARTTLS while not enabling it"
              + " would send in the clear");
    }
    username = blankToNull(username);
    password = blankToNull(password);
    replyTo = blankToNull(replyTo);
    timeout = timeout == null ? DEFAULT_TIMEOUT : timeout;
    if (!timeout.isPositive()) {
      throw new IllegalArgumentException("timeout must be positive, was: " + timeout);
    }
  }

  /**
   * The shape this record had before {@code startTlsRequired} existed, kept so a call site written
   * against it still compiles. STARTTLS stays opportunistic, which is what that call site got.
   */
  public SmtpConfig(
      final String host,
      final int port,
      final String username,
      final String password,
      final String from,
      final String replyTo,
      final boolean startTls,
      final Duration timeout) {
    this(host, port, username, password, from, replyTo, startTls, false, timeout);
  }

  /** A plain, unauthenticated server on the default 10-second timeout, STARTTLS attempted. */
  public static SmtpConfig of(final String host, final int port, final String from) {
    return new SmtpConfig(host, port, null, null, from, null, true, false, DEFAULT_TIMEOUT);
  }

  public SmtpConfig withCredentials(final String username, final String password) {
    return new SmtpConfig(
        host, port, username, password, from, replyTo, startTls, startTlsRequired, timeout);
  }

  public SmtpConfig withReplyTo(final String replyTo) {
    return new SmtpConfig(
        host, port, username, password, from, replyTo, startTls, startTlsRequired, timeout);
  }

  public SmtpConfig withStartTls(final boolean startTls) {
    return new SmtpConfig(
        host, port, username, password, from, replyTo, startTls, startTlsRequired, timeout);
  }

  /**
   * Recommended for any relay reached over a network you do not own — port 587 above all, where
   * STARTTLS is how the conversation becomes private at all.
   */
  public SmtpConfig withStartTlsRequired(final boolean startTlsRequired) {
    return new SmtpConfig(
        host, port, username, password, from, replyTo, startTls, startTlsRequired, timeout);
  }

  public SmtpConfig withTimeout(final Duration timeout) {
    return new SmtpConfig(
        host, port, username, password, from, replyTo, startTls, startTlsRequired, timeout);
  }

  public boolean hasCredentials() {
    return username != null;
  }

  /**
   * Overridden because the generated record {@code toString} would print {@code password} (and
   * {@code username}) verbatim — and this is exactly the kind of object that ends up interpolated
   * into a log line by someone debugging a connection that will not connect. Both are rendered as a
   * fixed mask instead, never the real value, so no caller can leak the credential just by logging
   * the config.
   */
  @Override
  public String toString() {
    return "SmtpConfig[host="
        + host
        + ", port="
        + port
        + ", username="
        + mask(username)
        + ", password="
        + mask(password)
        + ", from="
        + from
        + ", replyTo="
        + replyTo
        + ", startTls="
        + startTls
        + ", startTlsRequired="
        + startTlsRequired
        + ", timeout="
        + timeout
        + "]";
  }

  private static String mask(final String value) {
    return value == null ? "null" : "****";
  }

  private static String blankToNull(final String value) {
    return value == null || value.isBlank() ? null : value;
  }

  private static String requireText(final String value, final String field) {
    Objects.requireNonNull(value, field + " must not be null");
    if (value.isBlank()) {
      throw new IllegalArgumentException(field + " must not be blank");
    }
    return value;
  }
}
