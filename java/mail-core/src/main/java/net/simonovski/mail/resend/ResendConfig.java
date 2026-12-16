package net.simonovski.mail.resend;

import java.net.URI;
import java.time.Duration;
import java.util.Objects;

/**
 * What {@link ResendApiMailer} needs to reach Resend's email API: a credential, a sender identity,
 * and where to send.
 *
 * <p><strong>The API key must never be logged.</strong> It is a bearer credential for the whole
 * account, not a per-message token. {@code toString} masks it, so a stray {@code log.info(config)}
 * does not leak it; the {@code apiKey()} accessor still returns it.
 *
 * <p>{@code baseUri} exists so a test can point at a local stub and so a consumer behind an
 * outbound proxy can route through it — it is NOT a way to point this mailer at a different vendor.
 * A different provider's API is a different wire shape, and {@link ResendApiMailer} writes
 * Resend's.
 *
 * @param apiKey the bearer token sent as {@code authorization: Bearer <apiKey>}; required
 * @param senderEmail the address every message is sent as; required
 * @param senderName the display name beside it, or {@code null} for none; a blank string normalises
 *     to {@code null}
 * @param replyTo the default Reply-To address, or {@code null} for none; a blank string normalises
 *     to {@code null}; a {@link net.simonovski.mail.Mail}'s own Reply-To overrides this per message
 * @param baseUri the API root, defaulting to {@link #DEFAULT_BASE_URI}
 * @param timeout the HTTP connect and request timeout, defaulting to ten seconds; must be positive
 */
public record ResendConfig(
    String apiKey,
    String senderEmail,
    String senderName,
    String replyTo,
    URI baseUri,
    Duration timeout) {

  /** Resend's production email API. */
  public static final URI DEFAULT_BASE_URI = URI.create("https://api.resend.com");

  private static final Duration DEFAULT_TIMEOUT = Duration.ofSeconds(10);

  public ResendConfig {
    apiKey = required(apiKey, "apiKey");
    senderEmail = required(senderEmail, "senderEmail");
    senderName = blankToNull(senderName);
    replyTo = blankToNull(replyTo);
    baseUri = baseUri == null ? DEFAULT_BASE_URI : baseUri;
    if (baseUri.getScheme() == null || baseUri.getHost() == null) {
      throw new IllegalArgumentException("baseUri must be an absolute URI, was: " + baseUri);
    }
    timeout = timeout == null ? DEFAULT_TIMEOUT : timeout;
    if (timeout.isNegative() || timeout.isZero()) {
      throw new IllegalArgumentException("timeout must be positive, was: " + timeout);
    }
  }

  /** The minimum a config needs; every optional field takes its default. */
  public static ResendConfig of(final String apiKey, final String senderEmail) {
    return new ResendConfig(apiKey, senderEmail, null, null, null, null);
  }

  public ResendConfig withSenderName(final String senderName) {
    return new ResendConfig(apiKey, senderEmail, senderName, replyTo, baseUri, timeout);
  }

  public ResendConfig withReplyTo(final String replyTo) {
    return new ResendConfig(apiKey, senderEmail, senderName, replyTo, baseUri, timeout);
  }

  public ResendConfig withBaseUri(final URI baseUri) {
    return new ResendConfig(apiKey, senderEmail, senderName, replyTo, baseUri, timeout);
  }

  public ResendConfig withTimeout(final Duration timeout) {
    return new ResendConfig(apiKey, senderEmail, senderName, replyTo, baseUri, timeout);
  }

  /** The API key is masked, so a stray {@code log.info(config)} does not leak it. */
  @Override
  public String toString() {
    return "ResendConfig[apiKey=****, senderEmail="
        + senderEmail
        + ", senderName="
        + senderName
        + ", replyTo="
        + replyTo
        + ", baseUri="
        + baseUri
        + ", timeout="
        + timeout
        + "]";
  }

  private static String required(final String value, final String field) {
    Objects.requireNonNull(value, field + " must not be null");
    if (value.isBlank()) {
      throw new IllegalArgumentException(field + " must not be blank");
    }
    return value;
  }

  private static String blankToNull(final String value) {
    return value == null || value.isBlank() ? null : value;
  }
}
