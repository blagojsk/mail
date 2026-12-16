package net.simonovski.mail.smtp.spring;

import net.simonovski.mail.Mailer;
import net.simonovski.mail.TemplateCatalog;
import net.simonovski.mail.TemplateRenderer;
import net.simonovski.mail.smtp.SmtpConfig;
import net.simonovski.mail.smtp.SmtpMailer;
import net.simonovski.mail.spring.MailAutoConfiguration;
import net.simonovski.mail.spring.MailProperties;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Conditional;
import org.springframework.core.env.Environment;

/**
 * Registers an {@link SmtpMailer} when {@code mail.host} and {@code mail.from} are both set.
 *
 * <p>Ordered {@code before} {@link MailAutoConfiguration}, which is the whole mechanism behind
 * "SMTP wins": this bean definition is registered first, and the core module's own {@code Mailer}
 * bean is {@code @ConditionalOnMissingBean(Mailer.class)}, so it steps aside. A deployment with
 * both {@code mail.host} and {@code mail.brevo.api-key} set gets SMTP deterministically, rather
 * than whichever autoconfiguration the classpath happened to order first.
 *
 * <p>The properties are the core module's {@link MailProperties} — one class describing the whole
 * {@code mail.*} namespace, so an operator never has to know which artifact reads which key.
 *
 * <p>On a classpath without Spring, nothing loads this: it is named only from the Spring Boot
 * registration file that Spring Boot alone reads.
 */
@AutoConfiguration(before = MailAutoConfiguration.class)
public class SmtpMailAutoConfiguration {

  private static final System.Logger LOGGER =
      System.getLogger(SmtpMailAutoConfiguration.class.getName());

  /**
   * {@code renderer} is the core autoconfiguration's bean even though that class is processed after
   * this one — a bean method's arguments are resolved when the bean is instantiated, by which time
   * every definition exists. The ordering above governs registration, not injection.
   */
  @Bean
  @ConditionalOnMissingBean
  public static MailProperties mailProperties(final Environment environment) {
    return MailProperties.from(environment);
  }

  @Bean
  @Conditional(SmtpConfiguredCondition.class)
  @ConditionalOnBean(TemplateCatalog.class)
  @ConditionalOnMissingBean(Mailer.class)
  public Mailer smtpMailer(final MailProperties properties, final TemplateRenderer renderer) {
    LOGGER.log(
        System.Logger.Level.INFO,
        "Mail configured: SMTP {0}:{1} as {2}",
        properties.getHost(),
        properties.getPort(),
        properties.getFrom());
    return new SmtpMailer(smtpConfig(properties), renderer);
  }

  private SmtpConfig smtpConfig(final MailProperties properties) {
    SmtpConfig config =
        SmtpConfig.of(properties.getHost(), properties.getPort(), properties.getFrom())
            .withStartTls(properties.isStartTls())
            .withStartTlsRequired(properties.isStartTlsRequired())
            .withTimeout(properties.getTimeout())
            .withReplyTo(properties.getReplyTo());
    // Credentials are optional: a relay reached over a private network often has none, and
    // enabling SMTP AUTH against a server that does not offer it fails the send outright.
    if (!properties.getUsername().isBlank()) {
      config = config.withCredentials(properties.getUsername(), properties.getPassword());
    }
    return config;
  }
}
