package net.simonovski.mail;

import java.util.List;
import java.util.Map;

/**
 * One mail a {@link RecordingMailer} captured: the request that was made AND the finished text it
 * became.
 *
 * <p>Both halves matter. The request answers "did the right code path fire, for the right person,
 * in their language"; the rendered text answers "and does it say what we think it says". A double
 * that kept only template ids passes happily while the wording drifts, the placeholders go stale,
 * and the legally required sentence quietly disappears from a template nobody re-read.
 */
public record RecordedMail(Mail mail, RenderedMail rendered) {

  public String recipient() {
    return rendered.recipient();
  }

  public String locale() {
    return mail.locale();
  }

  public String templateId() {
    return mail.templateId();
  }

  public Map<String, String> variables() {
    return mail.variables();
  }

  /** Post-substitution. */
  public String subject() {
    return rendered.subject();
  }

  /** Post-substitution. */
  public String body() {
    return rendered.body();
  }

  /** Post-substitution and HTML-escaped, or {@code null} when the template had no HTML body. */
  public String htmlBody() {
    return rendered.htmlBody();
  }

  public boolean hasHtmlBody() {
    return rendered.hasHtmlBody();
  }

  /** The files this mail carried, in order; empty for none. */
  public List<Attachment> attachments() {
    return rendered.attachments();
  }

  /** The extra header fields this mail carried, in order; empty for none. */
  public Map<String, String> headers() {
    return rendered.headers();
  }

  /** The mail's own sender identity, or {@code null} when the transport's From applied. */
  public Sender sender() {
    return rendered.sender();
  }
}
