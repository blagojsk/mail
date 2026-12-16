package net.simonovski.mail.brevo;

import java.net.URI;
import java.time.Duration;
import java.util.Objects;

/**
 * What {@link BrevoApiMailer} needs to reach Brevo's transactional email API: a credential, a
 * sender identity, and where to send.
 *
 * <p><strong>The API key must never be logged.</strong> It is a bearer credential for the whole
 * account, not a per-message token. {@code toString} masks it, so a stray {@code log.info(config)}
 * does not leak it; the {@code apiKey()} accessor still returns it.
 *
 * <p>{@code baseUri} exists so a test can point at a local stub and so a consumer behind an
 * outbound proxy can route through it — it is NOT a way to point this mailer at a different vendor.
 * A different provider's API is a different wire shape, and {@link BrevoApiMailer} writes Brevo's.
 *
 * @param apiKey Brevo's {@code api-key} header value; required
 * @param senderEmail the {@code sender.email} every message is sent as; required
 * @param senderName the {@code sender.name}, or {@code null} for none (Brevo then shows the address
 *     alone); a blank string normalises to {@code null}
 * @param replyTo the default Reply-To address, or {@code null} for none; a blank string normalises
 *     to {@code null}; a {@link net.simonovski.mail.Mail}'s own Reply-To overrides this per message
 * @param baseUri the API root, defaulting to {@link #DEFAULT_BASE_URI}
 * @param timeout the HTTP connect and request timeout, defaulting to ten seconds; must be positive
 */
public record BrevoConfig(
    String apiKey,
    String senderEmail,
    String senderName,
    String replyTo,
    URI baseUri,
    Duration timeout) {

  /** Brevo's production transactional email API. */
  public static final URI DEFAULT_BASE_URI = URI.create("https://api.brevo.com/v3");

  private static final Duration DEFAULT_TIMEOUT = Duration.ofSeconds(10);

  public BrevoConfig {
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
  public static BrevoConfig of(final String apiKey, final String senderEmail) {
    return new BrevoConfig(apiKey, senderEmail, null, null, null, null);
  }

  public BrevoConfig withSenderName(final String senderName) {
    return new BrevoConfig(apiKey, senderEmail, senderName, replyTo, baseUri, timeout);
  }

  public BrevoConfig withReplyTo(final String replyTo) {
    return new BrevoConfig(apiKey, senderEmail, senderName, replyTo, baseUri, timeout);
  }

  public BrevoConfig withBaseUri(final URI baseUri) {
    return new BrevoConfig(apiKey, senderEmail, senderName, replyTo, baseUri, timeout);
  }

  public BrevoConfig withTimeout(final Duration timeout) {
    return new BrevoConfig(apiKey, senderEmail, senderName, replyTo, baseUri, timeout);
  }

  /** The API key is masked, so a stray {@code log.info(config)} does not leak it. */
  @Override
  public String toString() {
    return "BrevoConfig[apiKey=****, senderEmail="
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
