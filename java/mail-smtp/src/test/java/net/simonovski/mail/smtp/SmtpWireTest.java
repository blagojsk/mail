package net.simonovski.mail.smtp;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.time.Duration;
import java.util.Map;
import java.util.Optional;
import net.simonovski.mail.Mail;
import net.simonovski.mail.MailTemplate;
import net.simonovski.mail.MailTransportException;
import net.simonovski.mail.TemplateRenderer;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

/** The conversation, asserted from the server's side, as the Go suite asserts it. */
class SmtpWireTest {

  private static final TemplateRenderer RENDERER =
      new TemplateRenderer((id, locale) -> Optional.of(new MailTemplate("Hi", "Body")));

  private static SmtpConfig config(final TestSmtpServer server) {
    return SmtpConfig.of("127.0.0.1", server.port(), "from@example.com")
        .withTimeout(Duration.ofSeconds(5));
  }

  private static Mail mail() {
    return Mail.of("to@example.com", "en", "welcome", Map.of());
  }

  @Test
  void startTlsUpgradesTheConnectionBeforeAuthenticatingAndDelivers() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().startTls().auth("user", "pw").start()) {
      new SmtpMailer(
              config(server).withCredentials("user", "pw").withStartTlsRequired(true),
              RENDERER,
              server.clientTrust())
          .send(mail());

      final TestSmtpServer.Delivery delivery = server.onlyDelivery();
      assertThat(delivery.tls()).isTrue();
      assertThat(delivery.authIdentity()).isEqualTo("user");
      assertThat(delivery.authOverTls()).isTrue();
      assertThat(delivery.mailFrom()).isEqualTo("from@example.com");
      assertThat(delivery.recipients()).containsExactly("to@example.com");
    }
  }

  @Test
  void startTlsIsUsedByDefaultWhenOfferedEvenWithoutRequiringIt() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().startTls().start()) {
      new SmtpMailer(config(server), RENDERER, server.clientTrust()).send(mail());

      assertThat(server.onlyDelivery().tls()).isTrue();
    }
  }

  @Test
  void withStartTlsDisabledTheConnectionIsNeverUpgraded() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().startTls().start()) {
      new SmtpMailer(config(server).withStartTls(false), RENDERER, server.clientTrust())
          .send(mail());

      assertThat(server.onlyDelivery().tls()).isFalse();
    }
  }

  @Test
  void withStartTlsDisabledCredentialsAreNotSentToAServerThatOnlyOffersAuthInsideTls()
      throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().startTls().auth("user", "pw").start()) {
      final SmtpMailer mailer =
          new SmtpMailer(
              config(server).withStartTls(false).withCredentials("user", "pw"),
              RENDERER,
              server.clientTrust());

      assertThatThrownBy(() -> mailer.send(mail())).isInstanceOf(MailTransportException.class);
      assertThat(server.authAttempts()).isZero();
      assertThat(server.deliveries()).isEmpty();
    }
  }

  @Test
  void aSelfSignedServerIsRefusedBeforeAnyCredentialsWithoutATrustedContext() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().startTls().auth("user", "pw").start()) {
      final SmtpMailer mailer =
          new SmtpMailer(config(server).withCredentials("user", "pw"), RENDERER);

      assertThatThrownBy(() -> mailer.send(mail())).isInstanceOf(MailTransportException.class);
      assertThat(server.authAttempts()).isZero();
      assertThat(server.deliveries()).isEmpty();
    }
  }

  @Test
  void theCertificateIsCheckedAgainstTheHostNotJustTheChain() throws Exception {
    try (TestSmtpServer server =
        TestSmtpServer.server().startTls().certificateFor("example.invalid").start()) {
      final SmtpMailer mailer =
          new SmtpMailer(config(server).withStartTlsRequired(true), RENDERER, server.clientTrust());

      assertThatThrownBy(() -> mailer.send(mail()))
          .isInstanceOf(MailTransportException.class)
          .satisfies(e -> assertThat(e.getCause()).isNotNull());
      assertThat(server.deliveries()).isEmpty();
    }
  }

  @Test
  void startTlsRequiredAgainstAServerThatOffersNoneRefusesToSendInTheClear() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().start()) {
      final SmtpMailer mailer = new SmtpMailer(config(server).withStartTlsRequired(true), RENDERER);

      assertThatThrownBy(() -> mailer.send(mail())).isInstanceOf(MailTransportException.class);
      assertThat(server.deliveries()).isEmpty();
    }
  }

  @Test
  void credentialsAgainstAServerThatOffersNoAuthFailTheSendOutright() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().start()) {
      final SmtpMailer mailer =
          new SmtpMailer(
              config(server).withStartTls(false).withCredentials("user", "pw"), RENDERER);

      assertThatThrownBy(() -> mailer.send(mail())).isInstanceOf(MailTransportException.class);
      assertThat(server.deliveries()).isEmpty();
    }
  }

  @Test
  void loginIsPreferredOverPlainWhenBothAreOffered() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().auth("user", "pw").start()) {
      new SmtpMailer(config(server).withStartTls(false).withCredentials("user", "pw"), RENDERER)
          .send(mail());

      assertThat(server.onlyDelivery().authMechanism()).isEqualTo("LOGIN");
    }
  }

  @Test
  void plainIsUsedWhenItIsTheOnlyMechanismOffered() throws Exception {
    try (TestSmtpServer server =
        TestSmtpServer.server().auth("user", "pw").mechanisms("PLAIN").start()) {
      new SmtpMailer(config(server).withStartTls(false).withCredentials("user", "pw"), RENDERER)
          .send(mail());

      assertThat(server.onlyDelivery().authMechanism()).isEqualTo("PLAIN");
    }
  }

  @Test
  void aServerOfferingNoMechanismWeSpeakIsRefusedWithoutSendingAnything() throws Exception {
    try (TestSmtpServer server =
        TestSmtpServer.server().auth("user", "pw").mechanisms("CRAM-MD5").start()) {
      final SmtpMailer mailer =
          new SmtpMailer(
              config(server).withStartTls(false).withCredentials("user", "pw"), RENDERER);

      assertThatThrownBy(() -> mailer.send(mail())).isInstanceOf(MailTransportException.class);
      assertThat(server.deliveries()).isEmpty();
    }
  }

  @Test
  void aServerThatRequiresAuthenticationRefusesAMailerWithoutCredentials() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().auth("user", "pw").requireAuth().start()) {
      final SmtpMailer mailer = new SmtpMailer(config(server).withStartTls(false), RENDERER);

      assertThatThrownBy(() -> mailer.send(mail()))
          .isInstanceOf(MailTransportException.class)
          .hasMessageContaining("to@example.com");
      assertThat(server.deliveries()).isEmpty();
    }
  }

  @ParameterizedTest
  @ValueSource(strings = {"mail", "rcpt", "data"})
  void aServerRefusalAtAnyStageIsATransportErrorCarryingTheServersAnswer(final String stage)
      throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().refuseAt(stage).start()) {
      final SmtpMailer mailer = new SmtpMailer(config(server).withStartTls(false), RENDERER);

      assertThatThrownBy(() -> mailer.send(mail()))
          .isInstanceOf(MailTransportException.class)
          .satisfies(e -> assertThat(chain(e)).contains("550"));
    }
  }

  @Test
  void aBodyCannotSmuggleASecondMessageThroughTheDataTerminator() throws Exception {
    final TemplateRenderer renderer =
        new TemplateRenderer(
            (id, locale) ->
                Optional.of(
                    new MailTemplate("Hi", "before\r\n.\r\nQUIT\r\nMAIL FROM:<x@y.z>\r\nafter")));
    try (TestSmtpServer server = TestSmtpServer.server().start()) {
      new SmtpMailer(config(server).withStartTls(false), renderer).send(mail());

      assertThat(server.deliveries()).hasSize(1);
      assertThat(server.onlyDelivery().dataText())
          .contains("before\r\n.\r\nQUIT\r\nMAIL FROM:<x@y.z>\r\nafter");
    }
  }

  @Test
  void aConfiguredFromThatIsNotAnAddressFailsBeforeAnyConnection() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().start()) {
      final SmtpMailer mailer =
          new SmtpMailer(
              SmtpConfig.of("127.0.0.1", server.port(), "not an address").withStartTls(false),
              RENDERER);

      assertThatThrownBy(() -> mailer.send(mail()))
          .isInstanceOf(MailTransportException.class)
          .hasCauseInstanceOf(IllegalArgumentException.class);
      assertThat(server.connections()).isZero();
    }
  }

  @Test
  void aConfiguredFromWithADisplayNameKeepsTheNameInTheHeaderAndTheBareAddressInTheEnvelope()
      throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().start()) {
      new SmtpMailer(
              SmtpConfig.of("127.0.0.1", server.port(), "Acme Team <from@example.com>")
                  .withStartTls(false),
              RENDERER)
          .send(mail());

      assertThat(server.onlyDelivery().mailFrom()).isEqualTo("from@example.com");
      assertThat(server.onlyDelivery().dataText())
          .contains("From: \"Acme Team\" <from@example.com>");
    }
  }

  @Test
  void theMessageCarriesADateAndAUniqueMessageIdInTheDomainOfFrom() throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().start()) {
      final SmtpMailer mailer = new SmtpMailer(config(server).withStartTls(false), RENDERER);
      mailer.send(mail());
      mailer.send(mail());

      final java.util.regex.Pattern id =
          java.util.regex.Pattern.compile("Message-ID: (<[0-9a-f]{32}@example\\.com>)\r\n");
      final java.util.List<String> ids =
          server.deliveries().stream()
              .map(
                  d -> {
                    final java.util.regex.Matcher m = id.matcher(d.dataText());
                    assertThat(m.find()).isTrue();
                    return m.group(1);
                  })
              .toList();
      assertThat(ids).doesNotHaveDuplicates();
      assertThat(server.deliveries().get(0).dataText())
          .containsPattern(
              "Date: \\w{3}, \\d{2} \\w{3} \\d{4} \\d{2}:\\d{2}:\\d{2} [+-]\\d{4}\r\n");
    }
  }

  private static String chain(final Throwable error) {
    final StringBuilder all = new StringBuilder();
    for (Throwable t = error; t != null; t = t.getCause()) {
      all.append(t.getMessage()).append(" | ");
      for (Exception next =
              t instanceof jakarta.mail.MessagingException m ? m.getNextException() : null;
          next != null;
          next = next instanceof jakarta.mail.MessagingException m ? m.getNextException() : null) {
        all.append(next.getMessage()).append(" | ");
      }
    }
    return all.toString();
  }
}
