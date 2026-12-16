package net.simonovski.mail;

import java.util.List;
import java.util.Objects;

/**
 * What a transport actually sends: an address and finished text, with every placeholder resolved.
 *
 * <p>Produced by {@link TemplateRenderer#render(Mail)} inside a {@link Mailer}, never handed in
 * from outside — the point of rendering late is that {@link RecordingMailer} captures the same
 * object a real transport would have written to the wire.
 *
 * <p>Not everything here is rendered — the Reply-To, the sender and the attachments travel through
 * unchanged, because a transport should read ONE object to write a message rather than reach back
 * into the {@link Mail} for the parts substitution did not touch.
 *
 * @param htmlBody the substituted HTML alternative, or {@code null} when the template had none
 * @param replyTo the effective Reply-To, or {@code null} for none
 * @param sender the mail's own sender identity, or {@code null} to send as the transport's From
 * @param attachments the mail's files, immutable and empty for none
 */
public record RenderedMail(
    String recipient,
    String subject,
    String body,
    String htmlBody,
    String replyTo,
    Sender sender,
    List<Attachment> attachments) {

  public RenderedMail {
    Objects.requireNonNull(attachments, "attachments must not be null (use List.of() for none)");
    attachments = List.copyOf(attachments);
  }

  public boolean hasHtmlBody() {
    return htmlBody != null;
  }

  public boolean hasReplyTo() {
    return replyTo != null;
  }

  public boolean hasSender() {
    return sender != null;
  }

  public boolean hasAttachments() {
    return !attachments.isEmpty();
  }
}
