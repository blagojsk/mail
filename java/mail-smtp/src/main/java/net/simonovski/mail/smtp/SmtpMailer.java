package net.simonovski.mail.smtp;

import jakarta.mail.Address;
import jakarta.mail.Authenticator;
import jakarta.mail.MessagingException;
import jakarta.mail.PasswordAuthentication;
import jakarta.mail.Session;
import jakarta.mail.Transport;
import jakarta.mail.internet.InternetAddress;
import jakarta.mail.internet.MimeMessage;
import java.io.IOException;
import java.io.OutputStream;
import java.util.Objects;
import java.util.Properties;
import javax.net.ssl.SSLContext;
import net.simonovski.mail.Mail;
import net.simonovski.mail.MailTransportException;
import net.simonovski.mail.Mailer;
import net.simonovski.mail.RenderedMail;
import net.simonovski.mail.TemplateRenderer;

/**
 * Sends mail over SMTP, via jakarta.mail.
 *
 * <p>jakarta.mail speaks the protocol (EHLO, STARTTLS, AUTH, MAIL, RCPT, DATA, timeouts); the
 * message itself is written by {@link WireMessage}, so the DATA is the Go module's DATA. The server
 * certificate is checked against the host name, and a consumer with a private CA passes an {@link
 * SSLContext} to the three-argument constructor.
 *
 * <p>Thread-safe: build one and share it, exactly as {@link Mailer} requires of every
 * implementation. The one thing this class builds is a {@code jakarta.mail} {@link Session}, and it
 * builds it exactly once, in the constructor — a {@code Session} is a fixed bag of connection
 * properties and an authenticator, nothing about it is per-message, so rebuilding one for every
 * {@link #send} would be pure overhead paid on every call for no benefit.
 *
 * <p>Holds the rest of the {@link Mailer} contract too: a template is rendered before anything
 * touches the network, so a broken template never opens a socket, and every failure — rendering or
 * transport — leaves this class as an exception, never a silent no-op.
 */
public final class SmtpMailer implements Mailer {

  private final SmtpConfig config;
  private final TemplateRenderer renderer;
  private final Session session;

  public SmtpMailer(final SmtpConfig config, final TemplateRenderer renderer) {
    this(config, renderer, null);
  }

  /**
   * @param tls the trust to apply to the STARTTLS upgrade, such as a private CA; {@code null} for
   *     the JVM's default
   */
  public SmtpMailer(
      final SmtpConfig config, final TemplateRenderer renderer, final SSLContext tls) {
    this.config = Objects.requireNonNull(config, "config must not be null");
    this.renderer = Objects.requireNonNull(renderer, "renderer must not be null");
    this.session = buildSession(config, tls);
  }

  /**
   * @throws net.simonovski.mail.TemplateNotFoundException if the catalogue has no template for this
   *     id and locale
   * @throws net.simonovski.mail.TemplateRenderingException if a placeholder has no variable, or the
   *     rendered subject is not a legal header value
   * @throws MailTransportException if the server refused the message or could not be reached
   */
  @Override
  public void send(final Mail mail) {
    final RenderedMail rendered = renderer.render(mail);
    try {
      final byte[] data =
          WireMessage.build(rendered, config.from(), config.replyTo(), WireMessage.now());
      final Address recipient =
          new InternetAddress(
              WireMessage.parseAddress(rendered.recipient(), "recipient").address());
      try (Transport transport = session.getTransport("smtp")) {
        transport.connect();
        if (config.hasCredentials() && !offersAuth(transport)) {
          throw new MessagingException(
              "authentication is configured but the server does not offer AUTH");
        }
        transport.sendMessage(new RawMessage(session, data), new Address[] {recipient});
      }
    } catch (final MessagingException | IllegalArgumentException e) {
      throw new MailTransportException(
          "failed to send mail to "
              + rendered.recipient()
              + " via "
              + config.host()
              + ":"
              + config.port(),
          e);
    }
  }

  @Override
  public String toString() {
    return "SmtpMailer[" + config + "]";
  }

  /**
   * jakarta.mail skips authentication, without a word, when the server does not advertise AUTH, so
   * a mailer with credentials would send in the clear and unauthenticated. The Go module refuses;
   * so does this. The reference implementation answers {@code supportsExtension}, which the API
   * does not declare, so it is asked reflectively; another provider that lacks it is trusted.
   */
  private static boolean offersAuth(final Transport transport) {
    try {
      return (boolean)
          transport
              .getClass()
              .getMethod("supportsExtension", String.class)
              .invoke(transport, "AUTH");
    } catch (final ReflectiveOperationException e) {
      return true;
    }
  }

  private static Session buildSession(final SmtpConfig config, final SSLContext tls) {
    final Properties props = new Properties();
    props.setProperty("mail.smtp.host", config.host());
    props.setProperty("mail.smtp.port", String.valueOf(config.port()));
    if (config.hasCredentials()) {
      props.setProperty("mail.smtp.auth", "true");
    }
    // "starttls.enable" alone is a preference: it upgrades to TLS when the server advertises
    // STARTTLS and falls back to a plaintext conversation, silently, when it does not.
    // "starttls.required" is the promise — jakarta.mail then fails the connection rather than
    // speak in the clear — and jakarta.mail reads it only when enable is true, which is why
    // SmtpConfig refuses the required-without-enable pair rather than writing it here.
    props.setProperty("mail.smtp.starttls.enable", String.valueOf(config.startTls()));
    props.setProperty("mail.smtp.starttls.required", String.valueOf(config.startTlsRequired()));
    props.setProperty("mail.smtp.ssl.checkserveridentity", "true");
    props.setProperty("mail.smtp.ssl.protocols", "TLSv1.2 TLSv1.3");
    if (tls != null) {
      props.put("mail.smtp.ssl.socketFactory", tls.getSocketFactory());
    }
    final String timeoutMillis = String.valueOf(config.timeout().toMillis());
    props.setProperty("mail.smtp.connectiontimeout", timeoutMillis);
    props.setProperty("mail.smtp.timeout", timeoutMillis);
    props.setProperty("mail.smtp.writetimeout", timeoutMillis);
    props.setProperty("mail.smtp.from", WireMessage.envelopeAddress(config.from()));
    if (config.hasCredentials()) {
      return Session.getInstance(props, credentialAuthenticator(config));
    }
    return Session.getInstance(props);
  }

  private static Authenticator credentialAuthenticator(final SmtpConfig config) {
    return new Authenticator() {
      @Override
      protected PasswordAuthentication getPasswordAuthentication() {
        return new PasswordAuthentication(config.username(), config.password());
      }
    };
  }

  /** A message whose bytes are already written: nothing is re-encoded or re-ordered on the way. */
  private static final class RawMessage extends MimeMessage {

    private final byte[] bytes;

    RawMessage(final Session session, final byte[] bytes) {
      super(session);
      this.bytes = bytes;
    }

    @Override
    public void writeTo(final OutputStream out, final String[] ignoreList) throws IOException {
      out.write(bytes);
    }
  }
}
