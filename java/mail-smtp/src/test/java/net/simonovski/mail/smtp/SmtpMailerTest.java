package net.simonovski.mail.smtp;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.icegreen.greenmail.configuration.GreenMailConfiguration;
import com.icegreen.greenmail.junit5.GreenMailExtension;
import com.icegreen.greenmail.util.ServerSetupTest;
import jakarta.mail.Address;
import jakarta.mail.MessagingException;
import jakarta.mail.Part;
import jakarta.mail.internet.InternetAddress;
import jakarta.mail.internet.MimeBodyPart;
import jakarta.mail.internet.MimeMessage;
import jakarta.mail.internet.MimeMultipart;
import java.io.IOException;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import net.simonovski.mail.Attachment;
import net.simonovski.mail.Mail;
import net.simonovski.mail.MailTemplate;
import net.simonovski.mail.MailTransportException;
import net.simonovski.mail.Sender;
import net.simonovski.mail.TemplateCatalog;
import net.simonovski.mail.TemplateNotFoundException;
import net.simonovski.mail.TemplateRenderer;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.RegisterExtension;

class SmtpMailerTest {

  private static final String TEMPLATE_ID = "welcome";
  private static final String LOCALE = "en";
  private static final String AUTH_USER = "smtpuser";
  private static final String AUTH_PASSWORD = "smtppass";

  // A user is preconfigured, but that alone does not make GreenMail demand authentication — a
  // client that sends no AUTH command is still accepted (see sendsAPlainMessage...). The user only
  // matters to the tests that deliberately authenticate.
  @RegisterExtension
  static GreenMailExtension greenMail =
      new GreenMailExtension(ServerSetupTest.SMTP)
          .withConfiguration(
              GreenMailConfiguration.aConfig()
                  .withUser("mailbox@example.com", AUTH_USER, AUTH_PASSWORD));

  @Test
  void sendsAPlainMessageWithFromToSubjectAndBody() throws Exception {
    final SmtpMailer mailer =
        new SmtpMailer(config(), rendererFor(template("Hello", "Welcome aboard.")));

    mailer.send(mailTo("recipient@example.com"));

    final MimeMessage received = onlyReceivedMessage();
    assertThat(received.getFrom()[0].toString()).contains("from@example.com");
    assertThat(received.getAllRecipients()[0].toString()).contains("recipient@example.com");
    assertThat(received.getSubject()).isEqualTo("Hello");
    assertThat(bodyOf(received)).isEqualTo("Welcome aboard.");
  }

  @Test
  void cyrillicSubjectAndBodyRoundTripCorrectly() throws Exception {
    final String subject = "Добредојде во Acme";
    final String body = "Ви благодариме што се регистриравте. Ова е порака на кирилица.";
    final SmtpMailer mailer = new SmtpMailer(config(), rendererFor(template(subject, body)));

    mailer.send(mailTo("recipient@example.com"));

    final MimeMessage received = onlyReceivedMessage();
    // getSubject() decodes the RFC 2047 encoded-word jakarta.mail wrote for a non-ASCII subject,
    // so this is the charset round-trip proof, not just an equality check.
    assertThat(received.getSubject()).isEqualTo(subject);
    assertThat(bodyOf(received)).isEqualTo(body);
  }

  @Test
  @DisplayName("a text-only template is still a single text/plain part, not a multipart of one")
  void aTextOnlyTemplateStaysASinglePart() throws Exception {
    final SmtpMailer mailer = new SmtpMailer(config(), rendererFor(template("Hi", "Body")));

    mailer.send(mailTo("recipient@example.com"));

    final MimeMessage received = onlyReceivedMessage();
    assertThat(received.getContentType()).startsWith("text/plain");
    assertThat(received.getContent()).isInstanceOf(String.class);
  }

  @Test
  @DisplayName("an HTML alternative is sent as multipart/alternative with the text part FIRST")
  void anHtmlBodyBecomesAMultipartAlternativeTextFirst() throws Exception {
    final SmtpMailer mailer =
        new SmtpMailer(
            config(), rendererFor(new MailTemplate("Hi", "Plain body", "<p>Rich {{who}}</p>")));

    mailer.send(mailWithVariables(Map.of("who", "<b>body</b>")));

    final MimeMessage received = onlyReceivedMessage();
    assertThat(received.getContentType()).startsWith("multipart/alternative");
    final MimeMultipart parts = (MimeMultipart) received.getContent();
    assertThat(parts.getCount()).isEqualTo(2);
    final MimeBodyPart text = (MimeBodyPart) parts.getBodyPart(0);
    final MimeBodyPart html = (MimeBodyPart) parts.getBodyPart(1);
    assertThat(text.getContentType()).startsWith("text/plain");
    assertThat(text.getContent()).isEqualTo("Plain body");
    assertThat(html.getContentType()).startsWith("text/html");
    // The value is escaped; the template's own markup is not.
    assertThat(html.getContent()).isEqualTo("<p>Rich &lt;b&gt;body&lt;/b&gt;</p>");
  }

  @Test
  @DisplayName("an attachment wraps the text body in multipart/mixed: body first, then the file")
  void anAttachmentBecomesAMultipartMixedWithTheBodyFirst() throws Exception {
    final byte[] pdf = "%PDF-1.7 body".getBytes(StandardCharsets.UTF_8);
    final SmtpMailer mailer = new SmtpMailer(config(), rendererFor(template("Hi", "Plain body")));

    mailer.send(
        mailTo("recipient@example.com")
            .withAttachments(List.of(new Attachment("invoice.pdf", "application/pdf", pdf))));

    final MimeMessage received = onlyReceivedMessage();
    assertThat(received.getContentType()).startsWith("multipart/mixed");
    final MimeMultipart parts = (MimeMultipart) received.getContent();
    assertThat(parts.getCount()).isEqualTo(2);

    final MimeBodyPart body = (MimeBodyPart) parts.getBodyPart(0);
    assertThat(body.getContentType()).startsWith("text/plain");
    assertThat(body.getContent()).isEqualTo("Plain body");

    final MimeBodyPart attached = (MimeBodyPart) parts.getBodyPart(1);
    assertThat(attached.getDisposition()).isEqualTo(Part.ATTACHMENT);
    assertThat(attached.getFileName()).isEqualTo("invoice.pdf");
    assertThat(attached.getContentType()).startsWith("application/pdf");
    assertThat(attached.getHeader("Content-Transfer-Encoding")).containsExactly("base64");
    // Decoded, not as it travelled: getInputStream undoes the transfer encoding, so this is the
    // proof the bytes arrive identical to the ones attached.
    assertThat(attached.getInputStream().readAllBytes()).isEqualTo(pdf);
  }

  @Test
  @DisplayName(
      "with an HTML body too, the alternative is nested inside the mixed part rather than flattened beside the file")
  void anAttachmentAndAnHtmlBodyNestAlternativeInsideMixed() throws Exception {
    final SmtpMailer mailer =
        new SmtpMailer(
            config(), rendererFor(new MailTemplate("Hi", "Plain body", "<p>Rich body</p>")));

    mailer.send(
        mailTo("recipient@example.com")
            .withAttachments(
                List.of(new Attachment("invoice.pdf", "application/pdf", new byte[] {1, 2, 3}))));

    final MimeMessage received = onlyReceivedMessage();
    assertThat(received.getContentType()).startsWith("multipart/mixed");
    final MimeMultipart mixed = (MimeMultipart) received.getContent();
    assertThat(mixed.getCount()).isEqualTo(2);

    final MimeBodyPart bodyPart = (MimeBodyPart) mixed.getBodyPart(0);
    assertThat(bodyPart.getContentType()).startsWith("multipart/alternative");
    final MimeMultipart alternative = (MimeMultipart) bodyPart.getContent();
    assertThat(alternative.getCount()).isEqualTo(2);
    assertThat(alternative.getBodyPart(0).getContentType()).startsWith("text/plain");
    assertThat(alternative.getBodyPart(1).getContentType()).startsWith("text/html");

    assertThat(((MimeBodyPart) mixed.getBodyPart(1)).getFileName()).isEqualTo("invoice.pdf");
  }

  @Test
  void twoAttachmentsArriveInOrderAfterTheBody() throws Exception {
    final SmtpMailer mailer = new SmtpMailer(config(), rendererFor(template("Hi", "Body")));

    mailer.send(
        mailTo("recipient@example.com")
            .withAttachments(
                List.of(
                    new Attachment("one.pdf", "application/pdf", new byte[] {1}),
                    new Attachment("two.csv", "text/csv", new byte[] {2}))));

    final MimeMultipart parts = (MimeMultipart) onlyReceivedMessage().getContent();
    assertThat(parts.getCount()).isEqualTo(3);
    assertThat(((MimeBodyPart) parts.getBodyPart(1)).getFileName()).isEqualTo("one.pdf");
    assertThat(((MimeBodyPart) parts.getBodyPart(2)).getFileName()).isEqualTo("two.csv");
  }

  @Test
  @DisplayName("a mail's own sender becomes the From header, name and address both")
  void aMailsOwnSenderBecomesTheFromHeader() throws Exception {
    final SmtpMailer mailer = new SmtpMailer(config(), rendererFor(template("Hi", "Body")));

    mailer.send(
        mailTo("recipient@example.com").withSender(Sender.of("org@example.com", "Org d.o.o.")));

    final InternetAddress from = (InternetAddress) onlyReceivedMessage().getFrom()[0];
    assertThat(from.getAddress()).isEqualTo("org@example.com");
    assertThat(from.getPersonal()).isEqualTo("Org d.o.o.");
  }

  @Test
  void aSenderWithoutANameIsTheAddressAlone() throws Exception {
    final SmtpMailer mailer = new SmtpMailer(config(), rendererFor(template("Hi", "Body")));

    mailer.send(mailTo("recipient@example.com").withSender(Sender.of("org@example.com")));

    assertThat(addressesOf(onlyReceivedMessage().getFrom())).containsExactly("org@example.com");
  }

  @Test
  @DisplayName("a non-ASCII display name travels as an RFC 2047 encoded word and decodes back")
  void aCyrillicSenderNameRoundTrips() throws Exception {
    final SmtpMailer mailer = new SmtpMailer(config(), rendererFor(template("Hi", "Body")));

    mailer.send(
        mailTo("recipient@example.com").withSender(Sender.of("org@example.com", "Акме ДОО")));

    final MimeMessage received = onlyReceivedMessage();
    assertThat(((InternetAddress) received.getFrom()[0]).getPersonal()).isEqualTo("Акме ДОО");
  }

  @Test
  @DisplayName("no sender leaves the config's From, exactly as before")
  void withoutASenderTheConfigsFromStands() throws Exception {
    final SmtpMailer mailer = new SmtpMailer(config(), rendererFor(template("Hi", "Body")));

    mailer.send(mailTo("recipient@example.com"));

    assertThat(addressesOf(onlyReceivedMessage().getFrom())).containsExactly("from@example.com");
  }

  @Test
  @DisplayName("a sender does not become the Reply-To — the config's own still applies")
  void aSenderLeavesReplyToToTheConfig() throws Exception {
    final SmtpConfig config = config().withReplyTo("configreply@example.com");
    final SmtpMailer mailer = new SmtpMailer(config, rendererFor(template("Hi", "Body")));

    mailer.send(mailTo("recipient@example.com").withSender(Sender.of("org@example.com")));

    final MimeMessage received = onlyReceivedMessage();
    assertThat(addressesOf(received.getReplyTo())).containsExactly("configreply@example.com");
  }

  @Test
  void configReplyToAppearsAsReplyToHeader() throws Exception {
    final SmtpConfig config = config().withReplyTo("configreply@example.com");
    final SmtpMailer mailer = new SmtpMailer(config, rendererFor(template("Hi", "Body")));

    mailer.send(mailTo("recipient@example.com"));

    final MimeMessage received = onlyReceivedMessage();
    assertThat(addressesOf(received.getReplyTo())).containsExactly("configreply@example.com");
  }

  @Test
  void mailReplyToOverridesConfigReplyTo() throws Exception {
    final SmtpConfig config = config().withReplyTo("configreply@example.com");
    final SmtpMailer mailer = new SmtpMailer(config, rendererFor(template("Hi", "Body")));

    mailer.send(mailTo("recipient@example.com").withReplyTo("mailreply@example.com"));

    final MimeMessage received = onlyReceivedMessage();
    assertThat(addressesOf(received.getReplyTo())).containsExactly("mailreply@example.com");
  }

  @Test
  void withNoReplyToAnywhereJakartaMailsOwnDefaultApplies() throws Exception {
    final SmtpMailer mailer = new SmtpMailer(config(), rendererFor(template("Hi", "Body")));

    mailer.send(mailTo("recipient@example.com"));

    final MimeMessage received = onlyReceivedMessage();
    // No Reply-To header was ever written — confirmed on the raw header, not through
    // MimeMessage's own accessor.
    assertThat(received.getHeader("Reply-To")).isNull();
    // MimeMessage.getReplyTo() is documented to fall back to the From address when the header is
    // absent, which is jakarta.mail's own default and not something this mailer added. Asserting
    // it here pins that the "no Reply-To anywhere" case is exactly this built-in fallback and
    // nothing else.
    assertThat(addressesOf(received.getReplyTo())).containsExactly("from@example.com");
  }

  @Test
  void authenticationSucceedsWithMatchingCredentials() throws Exception {
    final SmtpConfig config = config().withCredentials(AUTH_USER, AUTH_PASSWORD);
    final SmtpMailer mailer = new SmtpMailer(config, rendererFor(template("Hi", "Body")));

    mailer.send(mailTo("recipient@example.com"));

    assertThat(onlyReceivedMessage().getSubject()).isEqualTo("Hi");
  }

  @Test
  void authenticationFailsWithWrongCredentials() {
    final SmtpConfig config = config().withCredentials(AUTH_USER, "not-the-password");
    final SmtpMailer mailer = new SmtpMailer(config, rendererFor(template("Hi", "Body")));

    assertThatThrownBy(() -> mailer.send(mailTo("recipient@example.com")))
        .isInstanceOf(MailTransportException.class)
        .hasCauseInstanceOf(MessagingException.class);
    assertThat(greenMail.getReceivedMessages()).isEmpty();
  }

  @Test
  void sendToAnUnreachableServerThrowsMailTransportExceptionWithCauseAndNoPassword()
      throws Exception {
    final int closedPort = closedLocalPort();
    final SmtpConfig config =
        SmtpConfig.of("localhost", closedPort, "from@example.com")
            .withCredentials("someuser", "very-secret-password")
            .withTimeout(Duration.ofMillis(500));
    final SmtpMailer mailer = new SmtpMailer(config, rendererFor(template("Hi", "Body")));

    assertThatThrownBy(() -> mailer.send(mailTo("recipient@example.com")))
        .isInstanceOf(MailTransportException.class)
        .hasCauseInstanceOf(Exception.class)
        .satisfies(e -> assertThat(e.getMessage()).doesNotContain("very-secret-password"));
  }

  @Test
  void templateFailurePreventsAnyConnectionAttempt() {
    final TemplateRenderer renderer = new TemplateRenderer((id, loc) -> Optional.empty());
    final SmtpMailer mailer = new SmtpMailer(config(), renderer);

    assertThatThrownBy(() -> mailer.send(mailTo("recipient@example.com")))
        .isInstanceOf(TemplateNotFoundException.class);
    assertThat(greenMail.getReceivedMessages()).isEmpty();
  }

  @Test
  @DisplayName(
      "startTls without startTlsRequired is opportunistic: a server offering no STARTTLS is still spoken to")
  void startTlsTrueAgainstAPlainServerStillDelivers() throws Exception {
    final SmtpConfig config = config().withStartTls(true);
    final SmtpMailer mailer = new SmtpMailer(config, rendererFor(template("Hi", "Body")));

    mailer.send(mailTo("recipient@example.com"));

    assertThat(onlyReceivedMessage().getSubject()).isEqualTo("Hi");
  }

  @Test
  @DisplayName(
      "startTlsRequired against that same server refuses to send rather than fall back to plaintext")
  void startTlsRequiredAgainstAPlainServerRefusesToSend() {
    final SmtpConfig config = config().withStartTlsRequired(true);
    final SmtpMailer mailer = new SmtpMailer(config, rendererFor(template("Hi", "Body")));

    assertThatThrownBy(() -> mailer.send(mailTo("recipient@example.com")))
        .isInstanceOf(MailTransportException.class)
        .hasCauseInstanceOf(MessagingException.class)
        // The reason, not just the refusal: GreenMail's plain server advertises no STARTTLS,
        // and jakarta.mail says so. Without this the test would also pass if the send had
        // failed for some unrelated reason and proved nothing about the flag.
        .satisfies(e -> assertThat(e.getCause().getMessage()).contains("STARTTLS"));
    assertThat(greenMail.getReceivedMessages()).isEmpty();
  }

  private SmtpConfig config() {
    return SmtpConfig.of("localhost", greenMail.getSmtp().getPort(), "from@example.com");
  }

  private static MailTemplate template(final String subject, final String body) {
    return new MailTemplate(subject, body);
  }

  private static Mail mailWithVariables(final Map<String, String> variables) {
    return new Mail("recipient@example.com", LOCALE, TEMPLATE_ID, variables, null);
  }

  private static TemplateRenderer rendererFor(final MailTemplate template) {
    final TemplateCatalog catalog =
        (id, locale) ->
            TEMPLATE_ID.equals(id) && LOCALE.equals(locale)
                ? Optional.of(template)
                : Optional.empty();
    return new TemplateRenderer(catalog);
  }

  private static Mail mailTo(final String recipient) {
    return Mail.of(recipient, LOCALE, TEMPLATE_ID, Map.of());
  }

  private MimeMessage onlyReceivedMessage() {
    final MimeMessage[] received = greenMail.getReceivedMessages();
    assertThat(received).hasSize(1);
    return received[0];
  }

  /**
   * NOT {@code GreenMailUtil.getBody}, which hands back the body still transfer-encoded. That is
   * invisible for ASCII, which travels as 7bit and compares equal — and wrong the moment a body is
   * Cyrillic, which jakarta.mail base64s, so the assertion would compare prose against base64.
   * {@code getContent()} undoes both the transfer encoding and the charset, which is the whole
   * round trip this suite is here to prove.
   */
  private static String bodyOf(final MimeMessage message) throws Exception {
    return (String) message.getContent();
  }

  private static String[] addressesOf(final Address[] addresses) {
    return Arrays.stream(addresses).map(Address::toString).toArray(String[]::new);
  }

  // GreenMail is bound to a fixed test port; a genuinely closed one is grabbed by opening and
  // immediately releasing a local socket, which gives a fast, deterministic "connection refused"
  // instead of relying on a timeout against an address that may or may not be routable in CI.
  private static int closedLocalPort() throws IOException {
    try (ServerSocket socket = new ServerSocket(0, 1, InetAddress.getLoopbackAddress())) {
      return socket.getLocalPort();
    }
  }
}
