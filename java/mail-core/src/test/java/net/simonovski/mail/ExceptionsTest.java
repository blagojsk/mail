package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;

import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class ExceptionsTest {

  @Nested
  class TemplateNotFound {

    @Test
    void exposesTemplateIdLocaleAndAMessageNamingBoth() {
      final TemplateNotFoundException exception = new TemplateNotFoundException("welcome", "mk");

      assertThat(exception.templateId()).isEqualTo("welcome");
      assertThat(exception.locale()).isEqualTo("mk");
      assertThat(exception.getMessage()).contains("welcome").contains("mk");
    }

    @Test
    void isAMailExceptionAndARuntimeException() {
      final TemplateNotFoundException exception = new TemplateNotFoundException("welcome", "mk");

      assertThat(exception).isInstanceOf(MailException.class).isInstanceOf(RuntimeException.class);
    }
  }

  @Nested
  class TemplateRendering {

    @Test
    void exposesTemplateIdAndThePresentVariableName() {
      final TemplateRenderingException exception =
          new TemplateRenderingException(
              "welcome", "name", "template 'welcome' references {{name}}");

      assertThat(exception.templateId()).isEqualTo("welcome");
      assertThat(exception.variableName()).contains("name");
    }

    @Test
    void variableNameIsEmptyWhenTheFailureIsNotAboutOneVariable() {
      final TemplateRenderingException exception =
          new TemplateRenderingException(
              "welcome", null, "a substituted value put a line break in the subject");

      assertThat(exception.templateId()).isEqualTo("welcome");
      assertThat(exception.variableName()).isEmpty();
    }

    @Test
    void isAMailExceptionAndARuntimeException() {
      final TemplateRenderingException exception =
          new TemplateRenderingException("welcome", "name", "message");

      assertThat(exception).isInstanceOf(MailException.class).isInstanceOf(RuntimeException.class);
    }
  }

  @Nested
  class Transport {

    @Test
    void theCauseFormHasAnEmptyStatusCodeAndKeepsTheCause() {
      final RuntimeException cause = new RuntimeException("connection reset");
      final MailTransportException exception =
          new MailTransportException("could not reach the SMTP host", cause);

      assertThat(exception.statusCode()).isEmpty();
      assertThat(exception.getCause()).isSameAs(cause);
    }

    @Test
    void theStatusCodeFormHasAPresentStatusCode() {
      final MailTransportException exception =
          new MailTransportException("the API refused the request", 401);

      assertThat(exception.statusCode()).hasValue(401);
    }

    @Test
    void isAMailExceptionAndARuntimeException() {
      final MailTransportException exception = new MailTransportException("message", 500);

      assertThat(exception).isInstanceOf(MailException.class).isInstanceOf(RuntimeException.class);
    }
  }
}
