package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class MailTest {

  private static final String RECIPIENT = "user@example.com";
  private static final String LOCALE = "mk";
  private static final String TEMPLATE_ID = "welcome";
  private static final Map<String, String> VARIABLES = Map.of("name", "Ана");

  @Nested
  class RequiredFields {

    @Test
    void nullRecipientThrowsNamingTheField() {
      assertThatThrownBy(() -> new Mail(null, LOCALE, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("recipient");
    }

    @Test
    void nullLocaleThrowsNamingTheField() {
      assertThatThrownBy(() -> new Mail(RECIPIENT, null, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("locale");
    }

    @Test
    void nullTemplateIdThrowsNamingTheField() {
      assertThatThrownBy(() -> new Mail(RECIPIENT, LOCALE, null, VARIABLES, null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("templateId");
    }

    @Test
    void blankRecipientThrows() {
      assertThatThrownBy(() -> new Mail("   ", LOCALE, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void blankLocaleThrows() {
      assertThatThrownBy(() -> new Mail(RECIPIENT, "   ", TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void blankTemplateIdThrows() {
      assertThatThrownBy(() -> new Mail(RECIPIENT, LOCALE, "   ", VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }
  }

  @Nested
  class Variables {

    @Test
    void nullVariablesThrows() {
      assertThatThrownBy(() -> new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, null, null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("variables");
    }

    @Test
    @DisplayName(
        "the variables map is copied at construction, so mutating the source afterwards does not reach the Mail")
    void variablesAreDefensivelyCopied() {
      final Map<String, String> source = new HashMap<>(Map.of("name", "Ана"));
      final Mail mail = new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, source, null);

      source.put("name", "Someone else");
      source.put("extra", "added later");

      assertThat(mail.variables()).containsExactly(Map.entry("name", "Ана"));
    }

    @Test
    void variablesAreImmutable() {
      final Mail mail = new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES, null);

      assertThatThrownBy(() -> mail.variables().put("more", "value"))
          .isInstanceOf(UnsupportedOperationException.class);
    }

    @Test
    void nullKeyInVariablesIsRejected() {
      final Map<String, String> withNullKey = new HashMap<>();
      withNullKey.put(null, "value");

      assertThatThrownBy(() -> new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, withNullKey, null))
          .isInstanceOf(NullPointerException.class);
    }

    @Test
    void nullValueInVariablesIsRejected() {
      final Map<String, String> withNullValue = new HashMap<>();
      withNullValue.put("name", null);

      assertThatThrownBy(() -> new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, withNullValue, null))
          .isInstanceOf(NullPointerException.class);
    }
  }

  @Nested
  class Locale {

    @Test
    void upperCaseLanguageNormalisesToLowerCase() {
      assertThat(new Mail(RECIPIENT, "MK", TEMPLATE_ID, VARIABLES, null).locale()).isEqualTo("mk");
    }

    @Test
    void languageRegionNormalisesToCanonicalCasing() {
      assertThat(new Mail(RECIPIENT, "en-us", TEMPLATE_ID, VARIABLES, null).locale())
          .isEqualTo("en-US");
    }

    @Test
    void alreadyNormalisedTagStaysAsIs() {
      assertThat(new Mail(RECIPIENT, "mk", TEMPLATE_ID, VARIABLES, null).locale()).isEqualTo("mk");
    }

    @Test
    void surroundingWhitespaceIsTrimmed() {
      assertThat(new Mail(RECIPIENT, " mk ", TEMPLATE_ID, VARIABLES, null).locale())
          .isEqualTo("mk");
    }

    @Test
    void underscoreSeparatedTagIsRefused() {
      assertThatThrownBy(() -> new Mail(RECIPIENT, "mk_MK", TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void fullLanguageNameIsRefused() {
      assertThatThrownBy(() -> new Mail(RECIPIENT, "macedonian", TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void arbitraryTextIsRefused() {
      assertThatThrownBy(() -> new Mail(RECIPIENT, "not a tag", TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    @DisplayName(
        "\"und\" is a well-formed IETF tag (the undetermined language) and is accepted, unlike the other ill-formed inputs that also normalise to it")
    void undIsAcceptedAsALiteralTag() {
      assertThat(new Mail(RECIPIENT, "und", TEMPLATE_ID, VARIABLES, null).locale())
          .isEqualTo("und");
    }
  }

  @Nested
  class Address {

    @Test
    @DisplayName(
        "a recipient carrying a line feed or carriage return is refused, because it would inject arbitrary headers into the SMTP conversation")
    void headerInjectionCharactersAreRefused() {
      assertThatThrownBy(
              () ->
                  new Mail(
                      "user@example.com\r\nBcc: attacker@evil.com",
                      LOCALE,
                      TEMPLATE_ID,
                      VARIABLES,
                      null))
          .isInstanceOf(IllegalArgumentException.class);
      assertThatThrownBy(() -> new Mail("user@exa\nmple.com", LOCALE, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void otherIsoControlCharactersAreRefusedToo() {
      assertThatThrownBy(() -> new Mail("user@exa\tmple.com", LOCALE, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
      // Embedded, not at an edge, so String.trim() (which also strips chars <= U+0020) cannot
      // strip it away before the control-character check runs.
      assertThatThrownBy(
              () -> new Mail("user@exa\u0007mple.com", LOCALE, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void missingAtSignIsRefused() {
      assertThatThrownBy(() -> new Mail("no-at-sign", LOCALE, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void leadingAtSignIsRefused() {
      assertThatThrownBy(() -> new Mail("@leading", LOCALE, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void trailingAtSignIsRefused() {
      assertThatThrownBy(() -> new Mail("trailing@", LOCALE, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void twoAtSignsAreRefused() {
      assertThatThrownBy(() -> new Mail("two@at@signs", LOCALE, TEMPLATE_ID, VARIABLES, null))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void aNormalAddressIsAccepted() {
      assertThat(new Mail("jane.doe@example.com", LOCALE, TEMPLATE_ID, VARIABLES, null).recipient())
          .isEqualTo("jane.doe@example.com");
    }

    @Test
    void aPlusTaggedSubdomainAddressIsAccepted() {
      final String address = "jane.doe+newsletter@mail.example.co.uk";
      assertThat(new Mail(address, LOCALE, TEMPLATE_ID, VARIABLES, null).recipient())
          .isEqualTo(address);
    }

    @Test
    void theAddressIsTrimmed() {
      assertThat(new Mail("  user@example.com  ", LOCALE, TEMPLATE_ID, VARIABLES, null).recipient())
          .isEqualTo("user@example.com");
    }
  }

  @Nested
  class ReplyTo {

    @Test
    void nullStaysNullAndHasNoReplyTo() {
      final Mail mail = new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES, null);

      assertThat(mail.replyTo()).isNull();
      assertThat(mail.hasReplyTo()).isFalse();
    }

    @Test
    void blankNormalisesToNull() {
      final Mail mail = new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES, "   ");

      assertThat(mail.replyTo()).isNull();
      assertThat(mail.hasReplyTo()).isFalse();
    }

    @Test
    void aValidReplyToIsKept() {
      final Mail mail = new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES, "reply@example.com");

      assertThat(mail.replyTo()).isEqualTo("reply@example.com");
      assertThat(mail.hasReplyTo()).isTrue();
    }

    @Test
    void anInvalidReplyToIsRefused() {
      assertThatThrownBy(
              () -> new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES, "not-an-address"))
          .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void withReplyToReturnsACopyLeavingTheOriginalUntouched() {
      final Mail original = new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES, null);
      final Mail withReply = original.withReplyTo("reply@example.com");

      assertThat(original.replyTo()).isNull();
      assertThat(withReply.replyTo()).isEqualTo("reply@example.com");
      assertThat(withReply.recipient()).isEqualTo(original.recipient());
      assertThat(withReply.locale()).isEqualTo(original.locale());
      assertThat(withReply.templateId()).isEqualTo(original.templateId());
      assertThat(withReply.variables()).isEqualTo(original.variables());
    }
  }

  @Nested
  class Attachments {

    private static final Attachment INVOICE =
        new Attachment("invoice.pdf", "application/pdf", "bytes".getBytes(StandardCharsets.UTF_8));

    @Test
    @DisplayName("the pre-attachment constructor still compiles and still sends none")
    void theFiveArgumentConstructorCarriesNoAttachments() {
      final Mail mail = new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES, null);

      assertThat(mail.attachments()).isEmpty();
      assertThat(mail.hasAttachments()).isFalse();
    }

    @Test
    void ofCarriesNoAttachments() {
      assertThat(Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES).hasAttachments()).isFalse();
    }

    @Test
    void withAttachmentsReturnsACopyLeavingTheOriginalUntouched() {
      final Mail original = Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES);

      final Mail withInvoice = original.withAttachments(List.of(INVOICE));

      assertThat(original.hasAttachments()).isFalse();
      assertThat(withInvoice.attachments()).containsExactly(INVOICE);
      assertThat(withInvoice.recipient()).isEqualTo(original.recipient());
      assertThat(withInvoice.replyTo()).isEqualTo(original.replyTo());
    }

    @Test
    void theListIsDefensivelyCopiedAndImmutable() {
      final List<Attachment> source = new ArrayList<>(List.of(INVOICE));
      final Mail mail = Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES).withAttachments(source);

      source.clear();

      assertThat(mail.attachments()).containsExactly(INVOICE);
      assertThatThrownBy(() -> mail.attachments().add(INVOICE))
          .isInstanceOf(UnsupportedOperationException.class);
    }

    @Test
    void nullAttachmentsIsRejected() {
      assertThatThrownBy(
              () -> new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES, null, null, null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("attachments");
    }

    @Test
    void withReplyToKeepsTheAttachments() {
      final Mail mail =
          Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES)
              .withAttachments(List.of(INVOICE))
              .withReplyTo("reply@example.com");

      assertThat(mail.attachments()).containsExactly(INVOICE);
    }
  }

  @Nested
  class SenderIdentity {

    @Test
    @DisplayName(
        "no sender means the transport's configured From applies, as every mail did before")
    void aMailHasNoSenderByDefault() {
      assertThat(Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES).sender()).isNull();
      assertThat(Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES).hasSender()).isFalse();
      assertThat(new Mail(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES, null).hasSender()).isFalse();
    }

    @Test
    void withSenderReturnsACopyLeavingTheOriginalUntouched() {
      final Mail original = Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES);
      final Sender sender = Sender.of("org@example.com", "Org");

      final Mail sent = original.withSender(sender);

      assertThat(original.hasSender()).isFalse();
      assertThat(sent.sender()).isEqualTo(sender);
      assertThat(sent.recipient()).isEqualTo(original.recipient());
    }

    @Test
    @DisplayName(
        "a sender does not change Reply-To — who a mail is from and where a reply goes are separate")
    void aSenderLeavesReplyToAlone() {
      final Mail mail =
          Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES)
              .withReplyTo("support@example.com")
              .withSender(Sender.of("org@example.com"));

      assertThat(mail.replyTo()).isEqualTo("support@example.com");
      assertThat(mail.sender().email()).isEqualTo("org@example.com");
    }

    @Test
    void withAttachmentsKeepsTheSender() {
      final Sender sender = Sender.of("org@example.com");

      final Mail mail =
          Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES)
              .withSender(sender)
              .withAttachments(
                  List.of(
                      new Attachment(
                          "f.pdf", "application/pdf", "x".getBytes(StandardCharsets.UTF_8))));

      assertThat(mail.sender()).isEqualTo(sender);
    }
  }

  @Test
  void ofYieldsANullReplyTo() {
    final Mail mail = Mail.of(RECIPIENT, LOCALE, TEMPLATE_ID, VARIABLES);

    assertThat(mail.replyTo()).isNull();
    assertThat(mail.hasReplyTo()).isFalse();
  }
}
