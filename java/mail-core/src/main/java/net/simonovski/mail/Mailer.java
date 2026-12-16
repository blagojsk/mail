package net.simonovski.mail;

/**
 * Sends a {@link Mail}. The one thing a consumer depends on.
 *
 * <h2>The failure contract</h2>
 *
 * <p><strong>{@code send} throws.</strong> Every failure — an unknown template, a variable the
 * template needs and the caller did not supply, an SMTP server that refused, an API that answered
 * 401 — arrives as a {@link MailException}. Nothing is swallowed here.
 *
 * <p>That is a deliberate inversion of what most callers actually want. A transactional mail
 * usually accompanies a database write that has already succeeded, and failing the request because
 * a mail server was briefly unreachable would undo real work for a notification. So most consumers
 * will catch and log — and they SHOULD. But a library that swallowed on their behalf would take the
 * choice away from the one case where it matters: a mail that IS the mechanism rather than a notice
 * (an email-change confirmation link, a password reset) has nothing left to do if it was not sent,
 * and a caller that cannot tell will report success to a user who will never receive it. Throwing
 * puts the decision at the call site, which is the only place that knows which kind of mail this
 * is.
 *
 * <p>Implementations must not silently succeed. If a transport cannot report delivery failure —
 * {@link LoggingMailer} genuinely does not send — that is stated in its own javadoc, loudly.
 *
 * <h2>What rendering does not do</h2>
 *
 * <p>Substitution is strict and happens at SEND time: a placeholder with no matching variable is a
 * {@link TemplateRenderingException}, never an empty string. See {@link TemplateRenderer}.
 *
 * <p>Implementations are expected to be thread-safe: build one and share it.
 */
@FunctionalInterface
public interface Mailer {

  /**
   * @throws TemplateNotFoundException if the catalogue has no template for this id and locale
   * @throws TemplateRenderingException if a placeholder has no variable, or the rendered subject is
   *     not a legal header value
   * @throws MailTransportException if the transport refused or could not be reached
   */
  void send(Mail mail);
}
