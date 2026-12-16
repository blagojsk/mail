package net.simonovski.mail.smtp.spring;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.HashMap;
import java.util.Map;
import java.util.Optional;
import java.util.stream.Stream;
import net.simonovski.mail.LoggingMailer;
import net.simonovski.mail.Mailer;
import net.simonovski.mail.TemplateCatalog;
import net.simonovski.mail.brevo.BrevoApiMailer;
import net.simonovski.mail.resend.ResendApiMailer;
import net.simonovski.mail.smtp.SmtpMailer;
import net.simonovski.mail.spring.MailAutoConfiguration;
import org.junit.jupiter.api.Test;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.context.annotation.ImportCandidates;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.env.StandardEnvironment;
import org.springframework.core.env.SystemEnvironmentPropertySource;

/**
 * Transport selection from the exact MAIL_* environment names, in the order of the Go module's
 * config.NewMailer: SMTP, then a refusal for two HTTP keys, then Brevo, then Resend, then the
 * logging mailer that lets the application start.
 */
class SmtpEnvironmentNamesTest {

  private final ApplicationContextRunner runner =
      new ApplicationContextRunner()
          .withConfiguration(
              AutoConfigurations.of(SmtpMailAutoConfiguration.class, MailAutoConfiguration.class))
          .withUserConfiguration(CatalogConfiguration.class);

  private ApplicationContextRunner environment(final String... assignments) {
    final Map<String, Object> variables = new HashMap<>();
    Stream.of(assignments)
        .forEach(
            a -> variables.put(a.substring(0, a.indexOf('=')), a.substring(a.indexOf('=') + 1)));
    return runner.withInitializer(
        context ->
            context
                .getEnvironment()
                .getPropertySources()
                .replace(
                    StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME,
                    new SystemEnvironmentPropertySource(
                        StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME, variables)));
  }

  @Test
  void bothAutoConfigurationsAreRegisteredForSpringBoot() {
    assertThat(
            ImportCandidates.load(AutoConfiguration.class, getClass().getClassLoader())
                .getCandidates())
        .contains(
            "net.simonovski.mail.spring.MailAutoConfiguration",
            "net.simonovski.mail.smtp.spring.SmtpMailAutoConfiguration");
  }

  @Test
  void hostAndFromSelectSmtpWithTheDocumentedDefaults() {
    environment("MAIL_HOST=smtp.example.com", "MAIL_FROM=no@example.com")
        .run(
            context -> {
              assertThat(context).getBean(Mailer.class).isInstanceOf(SmtpMailer.class);
              assertThat(context.getBean(Mailer.class).toString())
                  .contains("host=smtp.example.com")
                  .contains("port=587")
                  .contains("startTls=true")
                  .contains("startTlsRequired=false")
                  .contains("timeout=PT10S");
            });
  }

  @Test
  void everySmtpNameReachesTheMailerAndTheCredentialsStayMasked() {
    environment(
            "MAIL_HOST=smtp.example.com",
            "MAIL_FROM=no@example.com",
            "MAIL_REPLY_TO=hi@example.com",
            "MAIL_PORT=2525",
            "MAIL_USERNAME=user",
            "MAIL_PASSWORD=secret",
            "MAIL_START_TLS=true",
            "MAIL_START_TLS_REQUIRED=true",
            "MAIL_TIMEOUT=3s")
        .run(
            context -> {
              final String printed = context.getBean(Mailer.class).toString();
              assertThat(printed)
                  .contains("port=2525")
                  .contains("replyTo=hi@example.com")
                  .contains("startTlsRequired=true")
                  .contains("timeout=PT3S")
                  .contains("username=****")
                  .doesNotContain("secret");
            });
  }

  @Test
  void startTlsOffIsReadFromItsExactName() {
    environment("MAIL_HOST=smtp.example.com", "MAIL_FROM=no@example.com", "MAIL_START_TLS=false")
        .run(
            context ->
                assertThat(context.getBean(Mailer.class).toString()).contains("startTls=false"));
  }

  @Test
  void blankPortFlagAndTimeoutNamesKeepTheDefaults() {
    environment(
            "MAIL_HOST=smtp.example.com",
            "MAIL_FROM=no@example.com",
            "MAIL_PORT=",
            "MAIL_START_TLS=",
            "MAIL_START_TLS_REQUIRED=",
            "MAIL_TIMEOUT=")
        .run(
            context ->
                assertThat(context.getBean(Mailer.class).toString())
                    .contains("port=587")
                    .contains("startTls=true")
                    .contains("startTlsRequired=false")
                    .contains("timeout=PT10S"));
  }

  @Test
  void goSingleLetterBooleanSpellingsReachTheMailer() {
    environment(
            "MAIL_HOST=smtp.example.com",
            "MAIL_FROM=no@example.com",
            "MAIL_START_TLS=F",
            "MAIL_START_TLS_REQUIRED=f")
        .run(
            context ->
                assertThat(context.getBean(Mailer.class).toString())
                    .contains("startTls=false")
                    .contains("startTlsRequired=false"));
    environment(
            "MAIL_HOST=smtp.example.com",
            "MAIL_FROM=no@example.com",
            "MAIL_START_TLS=t",
            "MAIL_START_TLS_REQUIRED=T")
        .run(
            context ->
                assertThat(context.getBean(Mailer.class).toString())
                    .contains("startTls=true")
                    .contains("startTlsRequired=true"));
  }

  @Test
  void aBlankHostNameLeavesTheHostProperty() {
    environment("MAIL_HOST=", "MAIL_FROM=no@example.com")
        .withPropertyValues("mail.host=property.example.com")
        .run(
            context ->
                assertThat(context.getBean(Mailer.class).toString())
                    .contains("host=property.example.com"));
  }

  @Test
  void aNonBlankHostNameWinsOverTheHostProperty() {
    environment("MAIL_HOST=env.example.com", "MAIL_FROM=no@example.com")
        .withPropertyValues("mail.host=property.example.com")
        .run(
            context ->
                assertThat(context.getBean(Mailer.class).toString())
                    .contains("host=env.example.com"));
  }

  @Test
  void aNonBlankHostNameStillWinsWhenBootsBindingPostProcessorIsActive() {
    environment("MAIL_HOST=env.example.com", "MAIL_FROM=no@example.com")
        .withUserConfiguration(BindingPostProcessorConfiguration.class)
        .withPropertyValues("mail.host=property.example.com")
        .run(
            context ->
                assertThat(context.getBean(Mailer.class).toString())
                    .contains("host=env.example.com"));
  }

  @Test
  void requiringStartTlsWhileDisablingItRefusesStartup() {
    environment(
            "MAIL_HOST=smtp.example.com",
            "MAIL_FROM=no@example.com",
            "MAIL_START_TLS=false",
            "MAIL_START_TLS_REQUIRED=true")
        .run(context -> assertThat(context).hasFailed());
  }

  @Test
  void smtpWinsOverBothHttpKeys() {
    environment(
            "MAIL_HOST=smtp.example.com",
            "MAIL_FROM=no@example.com",
            "MAIL_BREVO_API_KEY=k",
            "MAIL_RESEND_API_KEY=k")
        .run(context -> assertThat(context).getBean(Mailer.class).isInstanceOf(SmtpMailer.class));
  }

  @Test
  void aBlankHostFallsThroughToBrevo() {
    environment("MAIL_HOST=", "MAIL_FROM=no@example.com", "MAIL_BREVO_API_KEY=k")
        .run(
            context ->
                assertThat(context).getBean(Mailer.class).isInstanceOf(BrevoApiMailer.class));
  }

  @Test
  void aBlankHostFallsThroughToResend() {
    environment("MAIL_HOST= ", "MAIL_FROM=no@example.com", "MAIL_RESEND_API_KEY=k")
        .run(
            context ->
                assertThat(context).getBean(Mailer.class).isInstanceOf(ResendApiMailer.class));
  }

  @Test
  void bothHttpKeysWithoutSmtpRefuseStartup() {
    environment("MAIL_FROM=no@example.com", "MAIL_BREVO_API_KEY=k", "MAIL_RESEND_API_KEY=k")
        .run(context -> assertThat(context).hasFailed());
  }

  @Test
  void withNoHostTheApplicationStartsOnTheLoggingMailer() {
    environment("MAIL_FROM=no@example.com", "MAIL_HOST=")
        .run(
            context ->
                assertThat(context)
                    .hasNotFailed()
                    .getBean(Mailer.class)
                    .isInstanceOf(LoggingMailer.class));
  }

  @Test
  void withNothingSetTheApplicationStartsOnTheLoggingMailer() {
    runner.run(
        context ->
            assertThat(context)
                .hasNotFailed()
                .getBean(Mailer.class)
                .isInstanceOf(LoggingMailer.class));
  }

  @Configuration(proxyBeanMethods = false)
  @EnableConfigurationProperties
  static class BindingPostProcessorConfiguration {}

  @Configuration(proxyBeanMethods = false)
  static class CatalogConfiguration {

    @Bean
    TemplateCatalog templateCatalog() {
      return (templateId, locale) -> Optional.empty();
    }
  }
}
