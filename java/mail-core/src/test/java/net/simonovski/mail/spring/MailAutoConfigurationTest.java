package net.simonovski.mail.spring;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.Optional;
import net.simonovski.mail.LoggingMailer;
import net.simonovski.mail.MailTemplate;
import net.simonovski.mail.Mailer;
import net.simonovski.mail.TemplateCatalog;
import net.simonovski.mail.TemplateRenderer;
import net.simonovski.mail.brevo.BrevoApiMailer;
import net.simonovski.mail.resend.ResendApiMailer;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

/**
 * The decision matrix: which {@link Mailer} a given set of properties produces.
 *
 * <p>This is what the {@code spring} package has to get right, and why it is proven here rather
 * than chased to a coverage percentage over property accessors. The present-but-empty cases are the
 * reason {@link net.simonovski.mail.smtp.spring.SmtpConfiguredCondition}-style binding exists at
 * all, and they would pass silently under {@code @ConditionalOnProperty}.
 *
 * <p>SMTP lives in the other artifact and is not on this module's classpath, so what is proven here
 * is Brevo-versus-logging plus the fallback a set-but-unusable SMTP configuration lands on.
 */
class MailAutoConfigurationTest {

  private final ApplicationContextRunner runner =
      new ApplicationContextRunner()
          .withConfiguration(AutoConfigurations.of(MailAutoConfiguration.class))
          .withUserConfiguration(CatalogConfiguration.class);

  @Nested
  @DisplayName("which mailer")
  class WhichMailer {

    @Test
    @DisplayName("nothing configured boots, with a mailer that only logs")
    void unconfigured() {
      runner.run(
          context ->
              assertThat(context)
                  .hasSingleBean(Mailer.class)
                  .getBean(Mailer.class)
                  .isInstanceOf(LoggingMailer.class));
    }

    @Test
    void brevoKeyAndFromSelectsBrevo() {
      runner
          .withPropertyValues("mail.brevo.api-key=xkeysib-abc", "mail.from=no@example.com")
          .run(
              context ->
                  assertThat(context).getBean(Mailer.class).isInstanceOf(BrevoApiMailer.class));
    }

    @Test
    @DisplayName("a Brevo key with no mail.from is a half-configuration, not a configuration")
    void brevoWithoutFromFallsBack() {
      runner
          .withPropertyValues("mail.brevo.api-key=xkeysib-abc")
          .run(
              context ->
                  assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
    }

    @Test
    void resendKeyAndFromSelectsResend() {
      runner
          .withPropertyValues("mail.resend.api-key=re_abc", "mail.from=no@example.com")
          .run(
              context ->
                  assertThat(context).getBean(Mailer.class).isInstanceOf(ResendApiMailer.class));
    }

    @Test
    @DisplayName("a Resend key with no mail.from is a half-configuration, not a configuration")
    void resendWithoutFromFallsBack() {
      runner
          .withPropertyValues("mail.resend.api-key=re_abc")
          .run(
              context ->
                  assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
    }

    @Test
    @DisplayName("mail.host without the mail-smtp artifact falls back rather than failing")
    void smtpWithoutTheSmtpArtifact() {
      runner
          .withPropertyValues("mail.host=smtp.example.com", "mail.from=no@example.com")
          .run(
              context ->
                  assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
    }
  }

  @Nested
  @DisplayName("both HTTP providers configured — a refusal, not a coin flip")
  class BothHttpProviders {

    @Test
    @DisplayName("both keys plus mail.from fails startup naming both properties")
    void bothKeysWithFromFailsStartup() {
      runner
          .withPropertyValues(
              "mail.brevo.api-key=xkeysib-abc",
              "mail.resend.api-key=re_abc",
              "mail.from=no@example.com")
          .run(
              context ->
                  assertThat(context.getStartupFailure())
                      .rootCause()
                      .hasMessageContaining("mail.brevo.api-key")
                      .hasMessageContaining("mail.resend.api-key"));
    }

    @Test
    @DisplayName("both keys with no mail.from also fails startup — judged on the keys alone")
    void bothKeysWithoutFromFailsStartup() {
      runner
          .withPropertyValues("mail.brevo.api-key=xkeysib-abc", "mail.resend.api-key=re_abc")
          .run(
              context ->
                  assertThat(context.getStartupFailure())
                      .rootCause()
                      .hasMessageContaining("mail.brevo.api-key")
                      .hasMessageContaining("mail.resend.api-key"));
    }
  }

  @Nested
  @DisplayName("present-but-empty, which is what an unset environment variable actually looks like")
  class PresentButEmpty {

    @Test
    @DisplayName("mail.brevo.api-key= (empty) is not configured")
    void emptyBrevoKey() {
      runner
          .withPropertyValues("mail.brevo.api-key=", "mail.from=no@example.com")
          .run(
              context ->
                  assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
    }

    @Test
    @DisplayName("mail.resend.api-key= (empty) is not configured")
    void emptyResendKey() {
      runner
          .withPropertyValues("mail.resend.api-key=", "mail.from=no@example.com")
          .run(
              context ->
                  assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
    }

    @Test
    @DisplayName("mail.from= (empty) disqualifies an otherwise complete Brevo configuration")
    void emptyFrom() {
      runner
          .withPropertyValues("mail.brevo.api-key=xkeysib-abc", "mail.from=")
          .run(
              context ->
                  assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
    }

    @Test
    @DisplayName("a blank-but-present host is not a host")
    void blankHost() {
      runner
          .withPropertyValues("mail.host=   ", "mail.from=no@example.com")
          .run(
              context ->
                  assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
    }
  }

  @Nested
  class Wiring {

    @Test
    @DisplayName("no TemplateCatalog bean, no Mailer — this library ships no wording")
    void noCatalogNoMailer() {
      new ApplicationContextRunner()
          .withConfiguration(AutoConfigurations.of(MailAutoConfiguration.class))
          .withPropertyValues("mail.brevo.api-key=xkeysib-abc", "mail.from=no@example.com")
          .run(
              context ->
                  assertThat(context)
                      .doesNotHaveBean(Mailer.class)
                      .doesNotHaveBean(TemplateRenderer.class));
    }

    @Test
    @DisplayName("a consumer's own Mailer wins over anything configured here")
    void consumerMailerWins() {
      runner
          .withPropertyValues("mail.brevo.api-key=xkeysib-abc", "mail.from=no@example.com")
          .withUserConfiguration(OwnMailerConfiguration.class)
          .run(
              context ->
                  assertThat(context)
                      .hasSingleBean(Mailer.class)
                      .getBean(Mailer.class)
                      .isSameAs(OwnMailerConfiguration.MAILER));
    }

    @Test
    void rendererIsRegisteredOverTheConsumersCatalog() {
      runner.run(
          context -> {
            assertThat(context).hasSingleBean(TemplateRenderer.class);
            assertThat(context.getBean(TemplateRenderer.class).requiredVariables("welcome", "mk"))
                .containsExactly("name");
          });
    }

    @Test
    void propertiesBindTheDocumentedNames() {
      runner
          .withPropertyValues(
              "mail.from=no@example.com",
              "mail.reply-to=hi@example.com",
              "mail.host=smtp.example.com",
              "mail.port=2525",
              "mail.username=user",
              "mail.password=secret",
              "mail.start-tls=false",
              "mail.start-tls-required=true",
              "mail.timeout=30s",
              "mail.brevo.api-key=xkeysib-abc",
              "mail.brevo.sender-name=Example",
              "mail.brevo.base-url=https://example.test/v3")
          .run(
              context -> {
                final MailProperties properties = context.getBean(MailProperties.class);
                assertThat(properties.getFrom()).isEqualTo("no@example.com");
                assertThat(properties.getReplyTo()).isEqualTo("hi@example.com");
                assertThat(properties.getHost()).isEqualTo("smtp.example.com");
                assertThat(properties.getPort()).isEqualTo(2525);
                assertThat(properties.getUsername()).isEqualTo("user");
                assertThat(properties.getPassword()).isEqualTo("secret");
                assertThat(properties.isStartTls()).isFalse();
                assertThat(properties.isStartTlsRequired()).isTrue();
                assertThat(properties.getTimeout().toSeconds()).isEqualTo(30);
                assertThat(properties.getBrevo().getSenderName()).isEqualTo("Example");
                assertThat(properties.getBrevo().getBaseUrl()).isEqualTo("https://example.test/v3");
                assertThat(properties.smtpConfigured()).isTrue();
                assertThat(properties.brevoConfigured()).isTrue();
                assertThat(properties.fromMissing()).isFalse();
                assertThat(properties.brevoConfig().senderName()).isEqualTo("Example");
                assertThat(properties.brevoConfig().replyTo()).isEqualTo("hi@example.com");
              });
    }

    @Test
    void resendPropertiesBindTheDocumentedNames() {
      runner
          .withPropertyValues(
              "mail.from=no@example.com",
              "mail.reply-to=hi@example.com",
              "mail.resend.api-key=re_abc",
              "mail.resend.sender-name=Example",
              "mail.resend.base-url=https://example.test")
          .run(
              context -> {
                final MailProperties properties = context.getBean(MailProperties.class);
                assertThat(properties.getResend().getApiKey()).isEqualTo("re_abc");
                assertThat(properties.getResend().getSenderName()).isEqualTo("Example");
                assertThat(properties.getResend().getBaseUrl()).isEqualTo("https://example.test");
                assertThat(properties.resendConfigured()).isTrue();
                assertThat(properties.bothHttpApiKeysConfigured()).isFalse();
                assertThat(properties.fromMissing()).isFalse();
                assertThat(properties.resendConfig().senderName()).isEqualTo("Example");
                assertThat(properties.resendConfig().replyTo()).isEqualTo("hi@example.com");
              });
    }

    @Test
    void fromMissingIsOnlyTrueWhenATransportWasNamed() {
      final MailProperties properties = new MailProperties();
      assertThat(properties.fromMissing()).isFalse();
      properties.setHost("smtp.example.com");
      assertThat(properties.fromMissing()).isTrue();
      properties.setFrom("no@example.com");
      assertThat(properties.fromMissing()).isFalse();
    }
  }

  @Configuration(proxyBeanMethods = false)
  static class CatalogConfiguration {

    @Bean
    TemplateCatalog templateCatalog() {
      return (templateId, locale) ->
          "welcome".equals(templateId) && "mk".equals(locale)
              ? Optional.of(new MailTemplate("Здраво {{name}}", "Добредојде."))
              : Optional.empty();
    }
  }

  @Configuration(proxyBeanMethods = false)
  static class OwnMailerConfiguration {

    static final Mailer MAILER = mail -> {};

    @Bean
    Mailer ownMailer() {
      return MAILER;
    }
  }
}
