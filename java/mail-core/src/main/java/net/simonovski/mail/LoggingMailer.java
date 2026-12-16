package net.simonovski.mail;

import java.util.Objects;

/**
 * <strong>Sends nothing.</strong> Renders each message and logs it at {@code WARNING} instead.
 *
 * <p>This is what an application with no mail configuration gets, and the reason it can boot at
 * all: a fresh clone, a demo deployment or a laptop should be usable without an SMTP account or an
 * API key, because a transactional mail — unlike, say, the object store an image-heavy product
 * cannot function without — is a notice rather than a load-bearing part of most flows.
 *
 * <p>{@code WARNING}, not {@code INFO}, deliberately. This class is a silent failure wearing a
 * disguise: every send succeeds and no mail arrives. The log level is the only thing standing
 * between that and an operator who believes mail works. It is also, locally, a feature — a mail
 * whose whole content is a confirmation link is readable straight out of the log, which is how a
 * developer completes an email change with no mail server at all.
 *
 * <p>The text body is what reaches the log, never the HTML alternative: the two say the same thing
 * by construction, and markup in a log line is noise a developer reading a confirmation link has to
 * scroll past.
 *
 * <p>Logging goes through {@link System.Logger}, the JDK's own facade, so this artifact stays free
 * of a logging dependency. Consumers bridge it to whatever they use: Spring Boot already routes it
 * (System.Logger to java.util.logging to SLF4J), and elsewhere {@code
 * org.slf4j:slf4j-jdk-platform-logging} on the classpath is the whole of it.
 */
public final class LoggingMailer implements Mailer {

  private static final System.Logger DEFAULT_LOGGER = System.getLogger("net.simonovski.mail");

  private final TemplateRenderer renderer;
  private final System.Logger logger;

  public LoggingMailer(final TemplateRenderer renderer) {
    this(renderer, DEFAULT_LOGGER);
  }

  /** With a logger of the consumer's own naming — and what the tests here assert against. */
  public LoggingMailer(final TemplateRenderer renderer, final System.Logger logger) {
    this.renderer = Objects.requireNonNull(renderer, "renderer must not be null");
    this.logger = Objects.requireNonNull(logger, "logger must not be null");
  }

  /**
   * Renders first, and lets a rendering failure travel. Not sending is one thing; hiding a template
   * that names a variable nobody supplies is another, and a deployment that is unconfigured today
   * will be configured tomorrow with that bug still in it.
   */
  @Override
  public void send(final Mail mail) {
    final RenderedMail rendered = renderer.render(mail);
    logger.log(
        System.Logger.Level.WARNING,
        "Mail is not configured — would have sent to {0}{1}: [{2}]\n{3}",
        rendered.recipient(),
        rendered.hasReplyTo() ? " (reply-to " + rendered.replyTo() + ")" : "",
        rendered.subject(),
        rendered.body());
  }
}
