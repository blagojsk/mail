package net.simonovski.mail;

import java.util.OptionalInt;

/**
 * The message was rendered and the transport would not deliver it: a refused SMTP conversation, an
 * unreachable host, an API answering 401 or 429.
 *
 * <p>The distinction from a template failure is worth keeping: a template failure will fail again
 * identically until code changes, while this one is often worth retrying and is frequently somebody
 * else's outage. A caller that swallows mail failures but alerts on configuration mistakes keys off
 * exactly this difference.
 */
public final class MailTransportException extends MailException {

  private final int statusCode;

  public MailTransportException(final String message, final Throwable cause) {
    super(message, cause);
    this.statusCode = -1;
  }

  /** For a transport that answers with an HTTP status; see {@link #statusCode()}. */
  public MailTransportException(final String message, final int statusCode) {
    super(message);
    this.statusCode = statusCode;
  }

  /** The HTTP status the API answered with, empty for a transport that has none (SMTP). */
  public OptionalInt statusCode() {
    return statusCode < 0 ? OptionalInt.empty() : OptionalInt.of(statusCode);
  }
}
