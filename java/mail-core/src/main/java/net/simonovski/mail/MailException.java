package net.simonovski.mail;

/**
 * The base of everything {@link Mailer#send(Mail)} throws — catch this to catch all of it.
 *
 * <p>Unchecked, because the common handling is a decision, not a ceremony: a caller either lets the
 * failure travel (the mail was the mechanism) or catches and logs (the mail was a notice), and a
 * checked exception would force every call site to write the second even when it means the first.
 * See {@link Mailer} for why nothing is swallowed inside this library.
 *
 * <p>A malformed {@link Mail} is NOT one of these: that is an {@link IllegalArgumentException} from
 * the record's own constructor, raised before anything was attempted, and it is a bug in the caller
 * rather than a message that failed to arrive.
 */
public class MailException extends RuntimeException {

  public MailException(final String message) {
    super(message);
  }

  public MailException(final String message, final Throwable cause) {
    super(message, cause);
  }
}
