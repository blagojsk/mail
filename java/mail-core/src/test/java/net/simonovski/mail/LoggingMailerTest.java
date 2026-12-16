package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.util.Map;
import java.util.ResourceBundle;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

class LoggingMailerTest {

  private static final String TEMPLATE_ID = "order-confirmation";
  private static final String LOCALE = "mk";
  private static final MailTemplate TEMPLATE =
      new MailTemplate("Order {{orderId}} confirmed", "Thanks {{name}}, your order is on the way.");

  private static TemplateRenderer renderer() {
    return new TemplateRenderer(Templates.singleton(TEMPLATE_ID, LOCALE, TEMPLATE));
  }

  @Test
  @DisplayName(
      "WARNING, because this mailer sends nothing — the log level is the only thing telling an operator mail is unconfigured")
  void logsAtWarningLevel() {
    final CapturingLogger logger = new CapturingLogger();
    final LoggingMailer mailer = new LoggingMailer(renderer(), logger);

    mailer.send(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("orderId", "123", "name", "Jane")));

    assertThat(logger.invoked).isTrue();
    assertThat(logger.level).isEqualTo(System.Logger.Level.WARNING);
  }

  @Test
  @DisplayName(
      "the rendered, post-substitution subject and body reach the log — not the template id")
  void logsTheRenderedSubjectAndBody() {
    final CapturingLogger logger = new CapturingLogger();
    final LoggingMailer mailer = new LoggingMailer(renderer(), logger);

    mailer.send(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("orderId", "123", "name", "Jane")));

    assertThat(logger.params)
        .contains("Order 123 confirmed", "Thanks Jane, your order is on the way.");
    assertThat(logger.format).doesNotContain(TEMPLATE_ID);
    for (final Object param : logger.params) {
      assertThat(String.valueOf(param)).doesNotContain(TEMPLATE_ID);
    }
  }

  @Test
  void includesTheReplyToFragmentWhenThereIsOne() {
    final CapturingLogger logger = new CapturingLogger();
    final LoggingMailer mailer = new LoggingMailer(renderer(), logger);

    mailer.send(
        Templates.mail(TEMPLATE_ID, LOCALE, Map.of("orderId", "123", "name", "Jane"))
            .withReplyTo("reply@example.com"));

    final String replyToFragment = (String) logger.params[1];
    assertThat(replyToFragment).contains("reply-to").contains("reply@example.com");
  }

  @Test
  void omitsTheReplyToFragmentWhenThereIsNone() {
    final CapturingLogger logger = new CapturingLogger();
    final LoggingMailer mailer = new LoggingMailer(renderer(), logger);

    mailer.send(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("orderId", "123", "name", "Jane")));

    final String replyToFragment = (String) logger.params[1];
    assertThat(replyToFragment).isEmpty();
  }

  @Test
  @DisplayName(
      "a rendering failure propagates — LoggingMailer renders before logging on purpose, so a broken template is never hidden behind a WARNING")
  void aRenderingFailurePropagatesRatherThanBeingLogged() {
    final CapturingLogger logger = new CapturingLogger();
    final LoggingMailer mailer = new LoggingMailer(renderer(), logger);

    assertThatThrownBy(() -> mailer.send(Templates.mail(TEMPLATE_ID, LOCALE, Map.of())))
        .isInstanceOf(TemplateRenderingException.class);

    assertThat(logger.invoked).isFalse();
  }

  @Test
  void nullRendererThrows() {
    assertThatThrownBy(() -> new LoggingMailer(null, new CapturingLogger()))
        .isInstanceOf(NullPointerException.class)
        .hasMessageContaining("renderer");
  }

  @Test
  void nullLoggerThrows() {
    assertThatThrownBy(() -> new LoggingMailer(renderer(), null))
        .isInstanceOf(NullPointerException.class)
        .hasMessageContaining("logger");
  }

  @Test
  @DisplayName(
      "the single-argument constructor delegates to the JDK's own named logger rather than requiring one")
  void singleArgumentConstructorUsesTheDefaultLogger() {
    final LoggingMailer mailer = new LoggingMailer(renderer());

    mailer.send(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("orderId", "123", "name", "Jane")));
    // No assertion beyond "did not throw": the point is exercising the delegating constructor,
    // not re-testing the JDK's System.Logger bridging.
  }

  /**
   * A minimal {@link System.Logger} that records what it was called with. {@code isLoggable} always
   * answers {@code true} so {@code send} is never skipped, and only the {@code (Level,
   * ResourceBundle, String, Object...)} overload is expected to fire — that is the one {@link
   * LoggingMailer}'s varargs call routes through, per the interface's own default method.
   */
  private static final class CapturingLogger implements System.Logger {

    private boolean invoked;
    private Level level;
    private String format;
    private Object[] params;

    @Override
    public String getName() {
      return "test";
    }

    @Override
    public boolean isLoggable(final Level level) {
      return true;
    }

    @Override
    public void log(
        final Level level, final ResourceBundle bundle, final String msg, final Throwable thrown) {
      this.invoked = true;
      this.level = level;
      this.format = msg;
      this.params = new Object[0];
    }

    @Override
    public void log(
        final Level level,
        final ResourceBundle bundle,
        final String format,
        final Object... params) {
      this.invoked = true;
      this.level = level;
      this.format = format;
      this.params = params;
    }
  }
}
