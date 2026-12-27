package net.simonovski.mail;

import java.util.List;
import java.util.Map;
import java.util.Objects;

/**
 * One transactional message, named rather than written: WHO it goes to, WHICH template says it, in
 * WHICH language, and the values that template needs.
 *
 * <p>Every component is a plain JDK type on purpose. This library never sees a consumer's domain —
 * no {@code User}, no {@code Subscription}, no {@code Order} appears in any signature here, and
 * none ever may. The alternative was tried: a mail service taking domain entities cannot be shared
 * between two products, cannot be tested without building the entity graph the template happens to
 * walk, and grows a new method every time a new message is added. A recipient is an address; the
 * rest is a template id and a map.
 *
 * <p>Rendering is deferred. A {@code Mail} is a request to send, not text — {@link
 * TemplateRenderer} turns it into a {@link RenderedMail} inside the {@link Mailer}, so what a
 * {@link RecordingMailer} captures in a test is the same text a real transport puts on the wire.
 *
 * @param recipient the destination address
 * @param locale an IETF language tag, normalised (see below)
 * @param templateId the key a {@link TemplateCatalog} resolves; this library never interprets it
 * @param variables the substitution values, immutable, neither keys nor values null
 * @param replyTo an optional Reply-To address, {@code null} when the transport's own default should
 *     stand; a blank string is normalised to {@code null}
 * @param attachments files travelling with this message, immutable and empty by default
 * @param sender who this message appears to come from, or {@code null} to send as the transport's
 *     configured From — see {@link Sender}
 * @param headers extra header fields such as {@code List-Unsubscribe}, immutable, empty by default,
 *     written in the given map's iteration order (pass a {@link java.util.LinkedHashMap} to fix it)
 */
public record Mail(
    String recipient,
    String locale,
    String templateId,
    Map<String, String> variables,
    String replyTo,
    List<Attachment> attachments,
    Sender sender,
    Map<String, String> headers) {

  /**
   * Rejects what cannot be a message rather than what merely looks unusual.
   *
   * <p>Every address goes through the same rule ({@link Addresses}), at construction, so every
   * transport in this library and every one added later inherits it instead of each remembering.
   *
   * <p>Failures here throw {@link IllegalArgumentException} or {@link NullPointerException}, NOT
   * {@link MailException}: a malformed {@code Mail} is a bug in the calling code, discovered before
   * anything was attempted, and it is a different thing from a mail that could not be delivered.
   */
  public Mail {
    recipient = Addresses.address(recipient, "recipient");
    locale = languageTag(locale);
    templateId = Addresses.requireText(templateId, "templateId");
    Objects.requireNonNull(variables, "variables must not be null (use Map.of() for none)");
    // Map.copyOf also rejects a null key or value, which is the same refusal the renderer would
    // make later with less to say about where it came from.
    variables = Map.copyOf(variables);
    replyTo = replyTo == null || replyTo.isBlank() ? null : Addresses.address(replyTo, "replyTo");
    Objects.requireNonNull(attachments, "attachments must not be null (use List.of() for none)");
    attachments = List.copyOf(attachments);
    headers = ExtraHeaders.copy(headers);
  }

  /** The shape this record had before extra headers existed, kept so a call site still compiles. */
  public Mail(
      final String recipient,
      final String locale,
      final String templateId,
      final Map<String, String> variables,
      final String replyTo,
      final List<Attachment> attachments,
      final Sender sender) {
    this(recipient, locale, templateId, variables, replyTo, attachments, sender, Map.of());
  }

  /**
   * The shape this record had before attachments existed, kept so a call site written against it
   * still compiles. No attachments, which is what that call site sent.
   */
  public Mail(
      final String recipient,
      final String locale,
      final String templateId,
      final Map<String, String> variables,
      final String replyTo) {
    this(recipient, locale, templateId, variables, replyTo, List.of(), null, Map.of());
  }

  /** A mail with no Reply-To of its own; the transport's configured one, if any, applies. */
  public static Mail of(
      final String recipient,
      final String locale,
      final String templateId,
      final Map<String, String> variables) {
    return new Mail(recipient, locale, templateId, variables, null, List.of(), null, Map.of());
  }

  /** This message's own Reply-To, which takes precedence over the transport's configured one. */
  public Mail withReplyTo(final String replyTo) {
    return new Mail(
        recipient, locale, templateId, variables, replyTo, attachments, sender, headers);
  }

  /** The files this message carries, replacing any it already had. */
  public Mail withAttachments(final List<Attachment> attachments) {
    return new Mail(
        recipient, locale, templateId, variables, replyTo, attachments, sender, headers);
  }

  /**
   * Send this one message as that identity, instead of the transport's configured From. Reply-To is
   * untouched: who a message is from and where a reply should go are separate decisions, and a
   * consumer overriding the first rarely means the second.
   */
  public Mail withSender(final Sender sender) {
    return new Mail(
        recipient, locale, templateId, variables, replyTo, attachments, sender, headers);
  }

  /**
   * Extra header fields for this message, replacing any it already had. SMTP writes them as header
   * lines; Brevo and Resend receive them in their {@code headers} object.
   *
   * @throws IllegalArgumentException for a header that may not be set, see {@code docs/contract.md}
   */
  public Mail withHeaders(final Map<String, String> headers) {
    return new Mail(
        recipient, locale, templateId, variables, replyTo, attachments, sender, headers);
  }

  public boolean hasHeaders() {
    return !headers.isEmpty();
  }

  public boolean hasReplyTo() {
    return replyTo != null;
  }

  public boolean hasAttachments() {
    return !attachments.isEmpty();
  }

  public boolean hasSender() {
    return sender != null;
  }

  /**
   * Case-normalised through the JDK's own tag parser, so a catalogue keyed on {@code "mk"} is not
   * missed by a caller who passed {@code "MK"} — and so the normalisation rule is the BCP 47 one
   * rather than something this library invented.
   *
   * <p>An ill-formed tag ({@code "mk_MK"}, {@code "macedonian"}) parses to the undefined locale,
   * which would otherwise become a catalogue lookup that finds nothing and a {@link
   * TemplateNotFoundException} naming a locale nobody asked for. Refused here instead, where the
   * caller's own mistake is still visible.
   */
  private static String languageTag(final String locale) {
    final String trimmed = Addresses.requireText(locale, "locale").trim();
    return LanguageTags.normalise(trimmed)
        .orElseThrow(
            () ->
                new IllegalArgumentException(
                    "locale must be an IETF language tag such as \"mk\" or \"en-US\", was: "
                        + trimmed));
  }
}
