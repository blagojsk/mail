package net.simonovski.mail.smtp.spring;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.Optional;
import net.simonovski.mail.LoggingMailer;
import net.simonovski.mail.MailTemplate;
import net.simonovski.mail.Mailer;
import net.simonovski.mail.TemplateCatalog;
import net.simonovski.mail.brevo.BrevoApiMailer;
import net.simonovski.mail.smtp.SmtpMailer;
import net.simonovski.mail.spring.MailAutoConfiguration;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

/**
 * The half of the decision matrix that needs BOTH artifacts on the classpath — which is only true
 * here, in the module that depends on the other one.
 *
 * <p>Both autoconfigurations are registered together, in the order Spring Boot would, so what these
 * tests prove is the real precedence rather than one class in isolation.
 */
class SmtpMailAutoConfigurationTest {

  private final ApplicationContextRunner runner =
      new ApplicationContextRunner()
          .withConfiguration(
              AutoConfigurations.of(SmtpMailAutoConfiguration.class, MailAutoConfiguration.class))
          .withUserConfiguration(CatalogConfiguration.class);

  @Test
  void hostAndFromSelectSmtp() {
    runner
        .withPropertyValues("mail.host=smtp.example.com", "mail.from=no@example.com")
        .run(
            context ->
                assertThat(context)
                    .hasSingleBean(Mailer.class)
                    .getBean(Mailer.class)
                    .isInstanceOf(SmtpMailer.class));
  }

  @Test
  @DisplayName("SMTP wins over Brevo when both are configured")
  void smtpBeatsBrevo() {
    runner
        .withPropertyValues(
            "mail.host=smtp.example.com",
            "mail.from=no@example.com",
            "mail.brevo.api-key=xkeysib-abc")
        .run(
            context ->
                assertThat(context)
                    .hasSingleBean(Mailer.class)
                    .getBean(Mailer.class)
                    .isInstanceOf(SmtpMailer.class));
  }

  @Test
  @DisplayName("no host leaves Brevo to it — the SMTP bean definition must not exist")
  void noHostLeavesBrevo() {
    runner
        .withPropertyValues("mail.brevo.api-key=xkeysib-abc", "mail.from=no@example.com")
        .run(
            context ->
                assertThat(context)
                    .hasSingleBean(Mailer.class)
                    .getBean(Mailer.class)
                    .isInstanceOf(BrevoApiMailer.class));
  }

  @Test
  @DisplayName("mail.host= (present but empty) is not configured, as an unset env var produces")
  void presentButEmptyHost() {
    runner
        .withPropertyValues("mail.host=", "mail.from=no@example.com")
        .run(
            context -> assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
  }

  @Test
  @DisplayName("a host with no mail.from is a half-configuration, and falls back loudly")
  void hostWithoutFrom() {
    runner
        .withPropertyValues("mail.host=smtp.example.com")
        .run(
            context -> assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
  }

  @Test
  void nothingConfiguredStillBoots() {
    runner.run(
        context ->
            assertThat(context)
                .hasSingleBean(Mailer.class)
                .getBean(Mailer.class)
                .isInstanceOf(LoggingMailer.class));
  }

  @Test
  @DisplayName("a consumer's own Mailer wins over a fully configured SMTP")
  void consumerMailerWins() {
    runner
        .withPropertyValues("mail.host=smtp.example.com", "mail.from=no@example.com")
        .withUserConfiguration(OwnMailerConfiguration.class)
        .run(
            context ->
                assertThat(context)
                    .hasSingleBean(Mailer.class)
                    .getBean(Mailer.class)
                    .isSameAs(OwnMailerConfiguration.MAILER));
  }

  @Test
  void credentialsAndReplyToReachTheMailer() {
    runner
        .withPropertyValues(
            "mail.host=smtp.example.com",
            "mail.port=2525",
            "mail.from=no@example.com",
            "mail.reply-to=hi@example.com",
            "mail.username=user",
            "mail.password=secret",
            "mail.start-tls=false")
        .run(
            context -> {
              assertThat(context).getBean(Mailer.class).isInstanceOf(SmtpMailer.class);
              // The password must not be reachable from a log line that prints the
              // mailer; SmtpConfig masks it in toString for exactly this reason.
              assertThat(context.getBean(Mailer.class).toString()).doesNotContain("secret");
            });
  }

  @Test
  @DisplayName("mail.start-tls-required reaches the mailer — proven by the pair the config refuses")
  void startTlsRequiredReachesTheConfig() {
    runner
        .withPropertyValues(
            "mail.host=smtp.example.com",
            "mail.from=no@example.com",
            "mail.start-tls=false",
            "mail.start-tls-required=true")
        .run(
            context ->
                assertThat(context)
                    .hasFailed()
                    .getFailure()
                    .hasMessageContaining("startTlsRequired"));
  }

  @Test
  void startTlsRequiredOnItsOwnStillBuildsTheMailer() {
    runner
        .withPropertyValues(
            "mail.host=smtp.example.com",
            "mail.from=no@example.com",
            "mail.start-tls-required=true")
        .run(
            context ->
                assertThat(context)
                    .hasSingleBean(Mailer.class)
                    .getBean(Mailer.class)
                    .isInstanceOf(SmtpMailer.class));
  }

  @Test
  void noCatalogNoMailer() {
    new ApplicationContextRunner()
        .withConfiguration(
            AutoConfigurations.of(SmtpMailAutoConfiguration.class, MailAutoConfiguration.class))
        .withPropertyValues("mail.host=smtp.example.com", "mail.from=no@example.com")
        .run(context -> assertThat(context).doesNotHaveBean(Mailer.class));
  }

  @Configuration(proxyBeanMethods = false)
  static class CatalogConfiguration {

    @Bean
    TemplateCatalog templateCatalog() {
      return (templateId, locale) -> Optional.of(new MailTemplate("Subject", "Body"));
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
