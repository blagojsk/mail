package net.simonovski.mail;

import java.util.Objects;

/**
 * The unsubstituted text of one message in one language, as a {@link TemplateCatalog} holds it.
 *
 * <p><strong>No wording ships in this library.</strong> Not a greeting, not a signature, not a
 * fallback subject — every character a recipient reads comes from the consumer's own catalogue.
 * Product text is a product's, and two products sharing this library must not end up sharing a
 * sentence neither of them wrote. Formatting is the same story: a date, a price or a quantity is
 * substituted as the string the consumer already formatted, because "1.234,56 ден." and "€1,234.56"
 * are decisions belonging to a product's own locale conventions, not to a mail transport.
 *
 * <h2>The HTML body is the alternative, never the message</h2>
 *
 * <p>{@code body} is mandatory and {@code htmlBody} is not, in that order and not the other way
 * round. A message with no text part is one a plain-text client, a screen reader and a spam filter
 * all read worse than they had to, and the text version is also what a consumer's own suite asserts
 * on. Both bodies are substituted from the same variables — so they cannot disagree about what the
 * message says — but only the HTML one escapes what it substitutes, because only there is a value
 * ambiguous with markup. See {@link TemplateRenderer}.
 *
 * @param subject a single header line — no line break, before or after substitution
 * @param body plain text; line breaks are yours to place
 * @param htmlBody the HTML alternative, or {@code null} for a text-only template. The markup is
 *     yours; the values substituted into it are escaped
 */
public record MailTemplate(String subject, String body, String htmlBody) {

  public MailTemplate {
    Objects.requireNonNull(subject, "subject must not be null");
    Objects.requireNonNull(body, "body must not be null");
    if (subject.isBlank()) {
      throw new IllegalArgumentException("subject must not be blank");
    }
    if (body.isBlank()) {
      throw new IllegalArgumentException("body must not be blank");
    }
    // Blank is refused rather than normalised to "no HTML body": a catalogue that produced an
    // empty string meant to produce something, and silently sending the text-only version is
    // the failure nobody sees until a recipient reads a mail that lost its formatting.
    if (htmlBody != null && htmlBody.isBlank()) {
      throw new IllegalArgumentException(
          "htmlBody must not be blank — pass null for a text-only template");
    }
    // Caught twice: here, where a template author's stray newline is cheapest to fix, and again
    // after substitution in TemplateRenderer, where a variable VALUE can introduce one that no
    // reading of the template would reveal.
    if (subject.indexOf('\n') >= 0 || subject.indexOf('\r') >= 0) {
      throw new IllegalArgumentException("subject must not contain a line break");
    }
  }

  /** A text-only template, which is what every template was before an HTML body was possible. */
  public MailTemplate(final String subject, final String body) {
    this(subject, body, null);
  }

  public boolean hasHtmlBody() {
    return htmlBody != null;
  }
}
