package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class TemplateRendererTest {

  private static final String TEMPLATE_ID = "welcome";
  private static final String LOCALE = "mk";

  private static TemplateRenderer rendererFor(final MailTemplate template) {
    return new TemplateRenderer(Templates.singleton(TEMPLATE_ID, LOCALE, template));
  }

  @Nested
  class Substitution {

    @Test
    void substitutesInSubjectAndBody() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Hello {{name}}", "Welcome, {{name}}!"));
      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("name", "Jane")));

      assertThat(rendered.subject()).isEqualTo("Hello Jane");
      assertThat(rendered.body()).isEqualTo("Welcome, Jane!");
    }

    @Test
    void theSamePlaceholderTwiceIsSubstitutedBothTimes() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Subject", "{{name}} and {{name}} again"));
      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("name", "Jane")));

      assertThat(rendered.body()).isEqualTo("Jane and Jane again");
    }

    @Test
    void severalPlaceholdersAreAllSubstituted() {
      final TemplateRenderer renderer =
          rendererFor(
              new MailTemplate(
                  "{{greeting}}, {{name}}", "Your order {{orderId}} totals {{total}}"));
      final RenderedMail rendered =
          renderer.render(
              Templates.mail(
                  TEMPLATE_ID,
                  LOCALE,
                  Map.of(
                      "greeting", "Hi",
                      "name", "Jane",
                      "orderId", "42",
                      "total", "10.00")));

      assertThat(rendered.subject()).isEqualTo("Hi, Jane");
      assertThat(rendered.body()).isEqualTo("Your order 42 totals 10.00");
    }

    @Test
    @DisplayName("a variable supplied but never referenced by the template is silently fine")
    void anUnreferencedSuppliedVariableIsFine() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Hello {{name}}", "Body"));
      final RenderedMail rendered =
          renderer.render(
              Templates.mail(TEMPLATE_ID, LOCALE, Map.of("name", "Jane", "unused", "whatever")));

      assertThat(rendered.subject()).isEqualTo("Hello Jane");
    }

    @Test
    void aTemplateWithNoPlaceholdersRendersUnchanged() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Static subject", "Static body, no variables here."));
      final RenderedMail rendered = renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of()));

      assertThat(rendered.subject()).isEqualTo("Static subject");
      assertThat(rendered.body()).isEqualTo("Static body, no variables here.");
    }

    @Test
    @DisplayName("Cyrillic subject, body and variable values render correctly")
    void cyrillicTextRendersCorrectly() {
      final TemplateRenderer renderer =
          rendererFor(
              new MailTemplate(
                  "Добредојде, {{name}}", "Здраво {{name}}, вашата нарачка е примена."));
      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("name", "Ана")));

      assertThat(rendered.subject()).isEqualTo("Добредојде, Ана");
      assertThat(rendered.body()).isEqualTo("Здраво Ана, вашата нарачка е примена.");
    }
  }

  @Nested
  class HtmlBody {

    @Test
    void aTemplateWithoutAnHtmlBodyRendersNone() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Body"));

      final RenderedMail rendered = renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of()));

      assertThat(rendered.htmlBody()).isNull();
      assertThat(rendered.hasHtmlBody()).isFalse();
    }

    @Test
    void bothBodiesAreSubstitutedFromTheSameVariables() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Hi {{name}}", "Hello {{name}}", "<p>Hello {{name}}</p>"));

      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("name", "Jane")));

      assertThat(rendered.body()).isEqualTo("Hello Jane");
      assertThat(rendered.htmlBody()).isEqualTo("<p>Hello Jane</p>");
      assertThat(rendered.hasHtmlBody()).isTrue();
    }

    @Test
    @DisplayName(
        "a substituted value is escaped in the HTML body and left verbatim in the text body")
    void substitutedValuesAreEscapedInTheHtmlBodyOnly() {
      final TemplateRenderer renderer =
          rendererFor(
              new MailTemplate("Subject", "Order for {{name}}", "<p>Order for {{name}}</p>"));

      final RenderedMail rendered =
          renderer.render(
              Templates.mail(TEMPLATE_ID, LOCALE, Map.of("name", "<b>Jane</b> & \"Co\"")));

      assertThat(rendered.body()).isEqualTo("Order for <b>Jane</b> & \"Co\"");
      assertThat(rendered.htmlBody())
          .isEqualTo("<p>Order for &lt;b&gt;Jane&lt;/b&gt; &amp; &quot;Co&quot;</p>");
    }

    @Test
    @DisplayName("the template author's own markup is untouched — only the values are escaped")
    void theTemplatesOwnMarkupSurvives() {
      final TemplateRenderer renderer =
          rendererFor(
              new MailTemplate(
                  "Subject",
                  "Body",
                  "<html><body><a href=\"https://example.com\">{{label}}</a></body></html>"));

      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("label", "Click <here>")));

      assertThat(rendered.htmlBody())
          .isEqualTo(
              "<html><body><a href=\"https://example.com\">Click &lt;here&gt;</a></body></html>");
    }

    @Test
    @DisplayName("a value cannot close an attribute and add one of its own")
    void aValueCannotBreakOutOfAnAttribute() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Subject", "Body", "<img alt=\"{{alt}}\">"));

      final RenderedMail rendered =
          renderer.render(
              Templates.mail(TEMPLATE_ID, LOCALE, Map.of("alt", "\" onerror=\"steal()")));

      assertThat(rendered.htmlBody()).isEqualTo("<img alt=\"&quot; onerror=&quot;steal()\">");
    }

    @Test
    void aMissingVariableInTheHtmlBodyThrowsNamingIt() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Subject", "Body", "<p>{{amount}}</p>"));

      assertThatThrownBy(() -> renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of())))
          .isInstanceOf(TemplateRenderingException.class)
          .hasMessageContaining("HTML body")
          .satisfies(
              ex ->
                  assertThat(((TemplateRenderingException) ex).variableName()).contains("amount"));
    }

    @Test
    void requiredVariablesIncludesTheHtmlBodysOwnPlaceholders() {
      final MailTemplate template =
          new MailTemplate("Hi {{name}}", "Body {{orderId}}", "<p>{{trackingUrl}}</p>");

      assertThat(TemplateRenderer.requiredVariables(template))
          .containsExactlyInAnyOrder("name", "orderId", "trackingUrl");
    }
  }

  @Nested
  class SinglePass {

    @Test
    @DisplayName(
        "a value that is itself \"{{other}}\" is inserted literally and never re-substituted, even when \"other\" is also supplied")
    void substitutionIsSinglePass() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "{{a}}"));
      final RenderedMail rendered =
          renderer.render(
              Templates.mail(
                  TEMPLATE_ID, LOCALE, Map.of("a", "{{other}}", "other", "should not appear")));

      assertThat(rendered.body()).isEqualTo("{{other}}");
    }

    @Test
    @DisplayName(
        "a value containing $1 and a backslash survives verbatim, pinning the Matcher.quoteReplacement call")
    void dollarAndBackslashSurviveVerbatim() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "{{a}}"));
      final String tricky = "price: $1\\total, path C:\\temp\\$2";
      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("a", tricky)));

      assertThat(rendered.body()).isEqualTo(tricky);
    }
  }

  @Nested
  class MissingVariable {

    @Test
    @DisplayName(
        "an unresolved variable must never reach a recipient as a blank — it throws instead")
    void aMissingVariableThrowsNamingTheTemplateAndTheVariable() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Subject", "Total: {{amount}}"));

      assertThatThrownBy(() -> renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of())))
          .isInstanceOf(TemplateRenderingException.class)
          .hasMessageContaining(TEMPLATE_ID)
          .hasMessageContaining("amount")
          .satisfies(
              ex -> {
                final TemplateRenderingException renderingException =
                    (TemplateRenderingException) ex;
                assertThat(renderingException.templateId()).isEqualTo(TEMPLATE_ID);
                assertThat(renderingException.variableName()).contains("amount");
              });
    }

    @Test
    void aMissingVariableInTheSubjectAlsoThrows() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Hello {{name}}", "Body"));

      assertThatThrownBy(() -> renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of())))
          .isInstanceOf(TemplateRenderingException.class)
          .satisfies(
              ex -> assertThat(((TemplateRenderingException) ex).variableName()).contains("name"));
    }
  }

  @Nested
  class SubjectLineBreak {

    @Test
    @DisplayName(
        "a substituted value that puts a line break in the SUBJECT throws, with no single variable to blame")
    void newlineInSubjectValueThrows() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject: {{a}}", "Body"));

      assertThatThrownBy(
              () ->
                  renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("a", "line1\nline2"))))
          .isInstanceOf(TemplateRenderingException.class)
          .satisfies(ex -> assertThat(((TemplateRenderingException) ex).variableName()).isEmpty());
    }

    @Test
    void theSameValueInTheBodyIsFine() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Body: {{a}}"));
      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("a", "line1\nline2")));

      assertThat(rendered.body()).isEqualTo("Body: line1\nline2");
    }
  }

  @Nested
  class TemplateResolution {

    @Test
    void unknownTemplateIdThrowsNamingIdAndLocale() {
      final TemplateRenderer renderer = new TemplateRenderer((id, locale) -> Optional.empty());

      assertThatThrownBy(
              () -> renderer.render(Templates.mail("unknown-template", LOCALE, Map.of())))
          .isInstanceOf(TemplateNotFoundException.class)
          .satisfies(
              ex -> {
                final TemplateNotFoundException notFound = (TemplateNotFoundException) ex;
                assertThat(notFound.templateId()).isEqualTo("unknown-template");
                assertThat(notFound.locale()).isEqualTo(LOCALE);
              });
    }

    @Test
    void knownIdWithUnknownLocaleThrowsNamingIdAndLocale() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Body"));

      assertThatThrownBy(() -> renderer.render(Templates.mail(TEMPLATE_ID, "en-US", Map.of())))
          .isInstanceOf(TemplateNotFoundException.class)
          .satisfies(
              ex -> {
                final TemplateNotFoundException notFound = (TemplateNotFoundException) ex;
                assertThat(notFound.templateId()).isEqualTo(TEMPLATE_ID);
                assertThat(notFound.locale()).isEqualTo("en-US");
              });
    }

    @Test
    @DisplayName(
        "no fallback: a catalogue holding only \"en\" asked for \"mk\" throws rather than returning the English text")
    void noFallbackAcrossLocales() {
      final TemplateCatalog englishOnly =
          Templates.singleton(TEMPLATE_ID, "en", new MailTemplate("Hello", "Body"));
      final TemplateRenderer renderer = new TemplateRenderer(englishOnly);

      assertThatThrownBy(() -> renderer.render(Templates.mail(TEMPLATE_ID, "mk", Map.of())))
          .isInstanceOf(TemplateNotFoundException.class)
          .satisfies(ex -> assertThat(((TemplateNotFoundException) ex).locale()).isEqualTo("mk"));
    }
  }

  @Nested
  class RequiredVariablesStatic {

    @Test
    void returnsTheUnionOfSubjectAndBodyPlaceholders() {
      final MailTemplate template =
          new MailTemplate("Hi {{name}}", "Order {{orderId}} for {{name}}");

      assertThat(TemplateRenderer.requiredVariables(template))
          .containsExactlyInAnyOrder("name", "orderId");
    }

    @Test
    void emptyForATemplateWithNoPlaceholders() {
      final MailTemplate template = new MailTemplate("Subject", "Body");

      assertThat(TemplateRenderer.requiredVariables(template)).isEmpty();
    }

    @Test
    void deduplicatesRepeatedPlaceholders() {
      final MailTemplate template = new MailTemplate("{{name}}", "{{name}} {{name}} {{name}}");

      assertThat(TemplateRenderer.requiredVariables(template)).containsExactly("name");
    }

    @Test
    void nullTemplateThrows() {
      assertThatThrownBy(() -> TemplateRenderer.requiredVariables(null))
          .isInstanceOf(NullPointerException.class);
    }
  }

  @Nested
  class RequiredVariablesResolved {

    @Test
    void resolvesThroughTheCatalog() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Hi {{name}}", "Body {{orderId}}"));

      final Set<String> required = renderer.requiredVariables(TEMPLATE_ID, LOCALE);

      assertThat(required).containsExactlyInAnyOrder("name", "orderId");
    }

    @Test
    void throwsTemplateNotFoundForAnUnknownTemplate() {
      final TemplateRenderer renderer = new TemplateRenderer((id, locale) -> Optional.empty());

      assertThatThrownBy(() -> renderer.requiredVariables("unknown", LOCALE))
          .isInstanceOf(TemplateNotFoundException.class);
    }
  }

  @Nested
  class Construction {

    @Test
    void nullCatalogThrows() {
      assertThatThrownBy(() -> new TemplateRenderer(null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("catalog");
    }

    @Test
    void renderingNullThrows() {
      final TemplateRenderer renderer = new TemplateRenderer((id, locale) -> Optional.empty());

      assertThatThrownBy(() -> renderer.render(null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("mail");
    }
  }

  @Nested
  class PlaceholderSyntax {

    @Test
    @DisplayName(
        "\"{{ name }}\" with internal spaces is not a placeholder and is left literally in the output")
    void spacesInsideBracesAreNotAPlaceholder() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Subject", "Hello {{ name }}"));
      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("name", "Jane")));

      assertThat(rendered.body()).isEqualTo("Hello {{ name }}");
    }

    @Test
    @DisplayName("single-brace \"{name}\" is not a placeholder and is left literally in the output")
    void singleBracesAreNotAPlaceholder() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Hello {name}"));
      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of("name", "Jane")));

      assertThat(rendered.body()).isEqualTo("Hello {name}");
    }

    @Test
    void aNameWithDotDashAndUnderscoreIsMatched() {
      final TemplateRenderer renderer =
          rendererFor(new MailTemplate("Subject", "{{first.name}} {{last-name}} {{full_name}}"));
      final RenderedMail rendered =
          renderer.render(
              Templates.mail(
                  TEMPLATE_ID,
                  LOCALE,
                  Map.of(
                      "first.name", "Jane",
                      "last-name", "Doe",
                      "full_name", "Jane Doe")));

      assertThat(rendered.body()).isEqualTo("Jane Doe Jane Doe");
    }
  }

  @Nested
  class RenderedMailFields {

    @Test
    void carriesTheMailsRecipientAndReplyTo() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Body"));
      final Mail mail =
          Templates.mail(TEMPLATE_ID, LOCALE, Map.of()).withReplyTo("reply@example.com");

      final RenderedMail rendered = renderer.render(mail);

      assertThat(rendered.recipient()).isEqualTo(mail.recipient());
      assertThat(rendered.replyTo()).isEqualTo("reply@example.com");
      assertThat(rendered.hasReplyTo()).isTrue();
    }

    @Test
    @DisplayName("attachments travel through unchanged — nothing about them is rendered")
    void carriesTheMailsAttachments() {
      final Attachment invoice =
          new Attachment(
              "invoice.pdf", "application/pdf", "bytes".getBytes(StandardCharsets.UTF_8));
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Body"));

      final RenderedMail rendered =
          renderer.render(
              Templates.mail(TEMPLATE_ID, LOCALE, Map.of()).withAttachments(List.of(invoice)));

      assertThat(rendered.attachments()).containsExactly(invoice);
      assertThat(rendered.hasAttachments()).isTrue();
    }

    @Test
    void carriesNoAttachmentsWhenTheMailHasNone() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Body"));

      final RenderedMail rendered = renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of()));

      assertThat(rendered.attachments()).isEmpty();
      assertThat(rendered.hasAttachments()).isFalse();
    }

    @Test
    void nullAttachmentsAreRejectedAtConstruction() {
      assertThatThrownBy(() -> new RenderedMail("to@example.com", "S", "B", null, null, null, null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("attachments");
    }

    @Test
    void carriesTheMailsSender() {
      final Sender sender = Sender.of("org@example.com", "Org");
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Body"));

      final RenderedMail rendered =
          renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of()).withSender(sender));

      assertThat(rendered.sender()).isEqualTo(sender);
      assertThat(rendered.hasSender()).isTrue();
    }

    @Test
    void carriesNoSenderWhenTheMailHasNone() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Body"));

      final RenderedMail rendered = renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of()));

      assertThat(rendered.sender()).isNull();
      assertThat(rendered.hasSender()).isFalse();
    }

    @Test
    void carriesANullReplyToWhenTheMailHasNone() {
      final TemplateRenderer renderer = rendererFor(new MailTemplate("Subject", "Body"));

      final RenderedMail rendered = renderer.render(Templates.mail(TEMPLATE_ID, LOCALE, Map.of()));

      assertThat(rendered.replyTo()).isNull();
      assertThat(rendered.hasReplyTo()).isFalse();
    }
  }
}
