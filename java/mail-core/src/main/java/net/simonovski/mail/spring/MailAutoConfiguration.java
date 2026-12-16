package net.simonovski.mail.spring;

import net.simonovski.mail.LoggingMailer;
import net.simonovski.mail.Mailer;
import net.simonovski.mail.TemplateCatalog;
import net.simonovski.mail.TemplateRenderer;
import net.simonovski.mail.brevo.BrevoApiMailer;
import net.simonovski.mail.resend.ResendApiMailer;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.core.env.Environment;

/**
 * Registers exactly one {@link Mailer}, chosen by what is configured.
 *
 * <p>Order of preference, highest first:
 *
 * <ol>
 *   <li>a {@link Mailer} the consumer defined themselves — always wins;
 *   <li>{@code SmtpMailer}, if {@code mail.host} and {@code mail.from} are set AND the {@code
 *       net.simonovski:mail-smtp} artifact is on the classpath (that artifact carries its own
 *       autoconfiguration, ordered before this one);
 *   <li>{@link BrevoApiMailer}, if {@code mail.brevo.api-key} and {@code mail.from} are set;
 *   <li>{@link ResendApiMailer}, if {@code mail.resend.api-key} and {@code mail.from} are set;
 *   <li>{@link LoggingMailer} — nothing configured, and the application boots anyway.
 * </ol>
 *
 * <p>That last step is the inversion this library exists to make available: an application should
 * start on a laptop, in a demo, and in a fresh clone with no mail account at all. It is the
 * opposite of how a load-bearing dependency (an object store holding every image, say) should
 * behave, and the difference is that a missing image breaks a page while a missing mail server
 * costs a notice.
 *
 * <h2>Why both HTTP providers configured at once is a refusal, not a precedence rule</h2>
 *
 * <p>SMTP outranks Brevo and Resend by construction — it is registered from an autoconfiguration
 * ordered before this one, so a deployment that also sets {@code mail.host} never reaches the check
 * below at all, and that is deliberate: SMTP winning is a documented default, not a guess. Brevo
 * and Resend have no such relationship to each other. They are two equal-precedence HTTP providers
 * with no rule stating which one a deployment "really" meant, so picking one silently would be a
 * coin flip dressed up as a feature. This class refuses to start instead — see {@link
 * MailProperties#bothHttpApiKeysConfigured()}.
 *
 * <h2>Why the decision is a bean method and not {@code @ConditionalOnProperty}</h2>
 *
 * <p>Because a property that is PRESENT AND EMPTY defeats it. Deployments almost always write
 * {@code host: ${MAIL_HOST:}} in their YAML so an unset environment variable has a default — which
 * makes {@code mail.host} present, empty, and {@code @ConditionalOnProperty} satisfied. The
 * condition would match on every machine that had never configured mail, and the failure would
 * surface as a connection refused at the first send rather than as anything a reader could see.
 * Binding the properties and asking a non-blank question is the only reading that matches what an
 * operator means.
 *
 * <h2>The catalogue is required</h2>
 *
 * <p>No {@link TemplateCatalog} bean, no {@link Mailer} bean. This library ships no wording at all
 * (see {@link net.simonovski.mail.MailTemplate}), so a mailer without a catalogue could not send
 * anything; failing to define the bean gives the consumer an unsatisfied-dependency error naming
 * {@code TemplateCatalog}, which is a truer description of what is missing than a mailer that
 * throws on its first call.
 */
@AutoConfiguration
public class MailAutoConfiguration {

  private static final System.Logger LOGGER =
      System.getLogger(MailAutoConfiguration.class.getName());

  @Bean
  @ConditionalOnMissingBean
  public static MailProperties mailProperties(final Environment environment) {
    return MailProperties.from(environment);
  }

  @Bean
  @ConditionalOnBean(TemplateCatalog.class)
  @ConditionalOnMissingBean
  public TemplateRenderer templateRenderer(final TemplateCatalog catalog) {
    return new TemplateRenderer(catalog);
  }

  @Bean
  @ConditionalOnBean(TemplateCatalog.class)
  @ConditionalOnMissingBean(Mailer.class)
  public Mailer mailer(final MailProperties properties, final TemplateRenderer renderer) {
    // Checked on the keys alone, before `from` enters into anything: see the class javadoc for
    // why this is a refusal and not a precedence rule between the two HTTP providers.
    if (properties.bothHttpApiKeysConfigured()) {
      throw new IllegalStateException(
          "Both mail.brevo.api-key and mail.resend.api-key are set. Configure exactly one"
              + " HTTP mail provider.");
    }
    if (properties.brevoConfigured()) {
      LOGGER.log(
          System.Logger.Level.INFO,
          "Mail configured: Brevo API at {0}, sending as {1}",
          properties.getBrevo().getBaseUrl(),
          properties.getFrom());
      return new BrevoApiMailer(properties.brevoConfig(), renderer);
    }
    if (properties.resendConfigured()) {
      LOGGER.log(
          System.Logger.Level.INFO,
          "Mail configured: Resend API at {0}, sending as {1}",
          properties.getResend().getBaseUrl(),
          properties.getFrom());
      return new ResendApiMailer(properties.resendConfig(), renderer);
    }
    warnAboutWhatIsMissing(properties);
    return new LoggingMailer(renderer);
  }

  /**
   * The three ways of arriving at {@link LoggingMailer} are not equally intentional, and only one
   * of them is fine. Said at WARNING because every one of them ends with mail that silently does
   * not arrive.
   */
  private void warnAboutWhatIsMissing(final MailProperties properties) {
    if (properties.fromMissing()) {
      LOGGER.log(
          System.Logger.Level.WARNING,
          "A mail transport is configured but `mail.from` is not, so nothing will be sent"
              + " — every message will be logged instead. Set MAIL_FROM to the address"
              + " messages should come from.");
      return;
    }
    if (properties.smtpConfigured()) {
      LOGGER.log(
          System.Logger.Level.WARNING,
          "`mail.host` is set but no SMTP mailer was created, so every message will be"
              + " logged instead of sent. Add the `net.simonovski:mail-smtp` artifact"
              + " to the classpath — SMTP lives in its own module.");
      return;
    }
    LOGGER.log(
        System.Logger.Level.WARNING,
        "Mail is not configured — every message will be logged at WARNING instead of sent."
            + " Set MAIL_HOST (with net.simonovski:mail-smtp on the classpath) or"
            + " MAIL_BREVO_API_KEY or MAIL_RESEND_API_KEY, plus MAIL_FROM, to send for real.");
  }
}
