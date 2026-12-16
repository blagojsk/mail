package net.simonovski.mail.smtp.spring;

import net.simonovski.mail.spring.MailProperties;
import org.springframework.context.annotation.Condition;
import org.springframework.context.annotation.ConditionContext;
import org.springframework.core.type.AnnotatedTypeMetadata;

/**
 * Whether {@code mail.host} and {@code mail.from} are both set to something.
 *
 * <p>A {@link Condition} rather than {@code @ConditionalOnProperty}, because
 * {@code @ConditionalOnProperty} treats a property that is PRESENT AND EMPTY as present — and
 * present-and-empty is exactly what a deployment writes. {@code host: ${MAIL_HOST:}} in a YAML file
 * gives an unset environment variable a blank default, which satisfies
 * {@code @ConditionalOnProperty} on every machine that never configured mail. Binding the
 * properties and asking {@link MailProperties#smtpConfigured()} is the same non-blank question an
 * operator means.
 *
 * <p>A {@link Condition} rather than a {@code null} return from the bean method, too, and that one
 * is subtler: {@code @ConditionalOnMissingBean} matches on bean DEFINITIONS, whose type comes from
 * the factory method's declared return type long before the method runs. A bean method that
 * returned {@code null} when SMTP was unconfigured would still have advertised a {@code Mailer},
 * and the core module's fallback — which steps aside for exactly that advertisement — would never
 * register the {@code LoggingMailer} that should have taken over. The definition has to not exist.
 */
public class SmtpConfiguredCondition implements Condition {

  @Override
  public boolean matches(final ConditionContext context, final AnnotatedTypeMetadata metadata) {
    return MailProperties.from(context.getEnvironment()).smtpConfigured();
  }
}
