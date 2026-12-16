package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

class MailTemplateTest {

  @Test
  void nullSubjectThrows() {
    assertThatThrownBy(() -> new MailTemplate(null, "body"))
        .isInstanceOf(NullPointerException.class)
        .hasMessageContaining("subject");
  }

  @Test
  void nullBodyThrows() {
    assertThatThrownBy(() -> new MailTemplate("subject", null))
        .isInstanceOf(NullPointerException.class)
        .hasMessageContaining("body");
  }

  @Test
  void blankSubjectThrows() {
    assertThatThrownBy(() -> new MailTemplate("   ", "body"))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  void blankBodyThrows() {
    assertThatThrownBy(() -> new MailTemplate("subject", "   "))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  @DisplayName(
      "a subject is one header line, so a line break in it is refused even before rendering")
  void subjectWithNewlineIsRefused() {
    assertThatThrownBy(() -> new MailTemplate("Hello\nthere", "body"))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  @DisplayName(
      "a subject is one header line, so a carriage return in it is refused even before rendering")
  void subjectWithCarriageReturnIsRefused() {
    assertThatThrownBy(() -> new MailTemplate("Hello\rthere", "body"))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  @DisplayName("the two-argument constructor is a text-only template, exactly as before")
  void twoArgumentConstructorLeavesNoHtmlBody() {
    final MailTemplate template = new MailTemplate("Subject", "Body");

    assertThat(template.htmlBody()).isNull();
    assertThat(template.hasHtmlBody()).isFalse();
  }

  @Test
  void anHtmlBodyIsKeptAsGiven() {
    final MailTemplate template = new MailTemplate("Subject", "Body", "<p>Body</p>");

    assertThat(template.htmlBody()).isEqualTo("<p>Body</p>");
    assertThat(template.hasHtmlBody()).isTrue();
  }

  @Test
  @DisplayName("a blank HTML body is refused rather than treated as no HTML body")
  void blankHtmlBodyThrows() {
    assertThatThrownBy(() -> new MailTemplate("Subject", "Body", "   "))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("htmlBody");
  }

  @Test
  @DisplayName("an HTML body cannot stand in for the text body — text stays mandatory")
  void anHtmlBodyDoesNotExcuseABlankTextBody() {
    assertThatThrownBy(() -> new MailTemplate("Subject", "   ", "<p>Body</p>"))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("body");
  }

  @Test
  void bodyWithNewlinesIsFine() {
    final MailTemplate template = new MailTemplate("Subject", "line one\nline two\r\nline three");

    assertThat(template.body()).isEqualTo("line one\nline two\r\nline three");
  }
}
