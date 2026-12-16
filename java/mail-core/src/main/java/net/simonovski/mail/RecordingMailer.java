package net.simonovski.mail;

import java.util.List;
import java.util.Objects;
import java.util.Optional;
import java.util.concurrent.CopyOnWriteArrayList;

/**
 * A {@link Mailer} that keeps every message in memory instead of sending it. The test double,
 * shipped rather than re-written in each consumer.
 *
 * <p><strong>It renders.</strong> A double that recorded the {@link Mail} alone would be the one
 * place a template's disagreement with its call site could hide: the suite passes, the placeholder
 * is never substituted, and the mail that goes out in production is the first one anybody renders.
 * Everything captured here went through the same {@link TemplateRenderer} a real transport uses, so
 * asserting on {@link RecordedMail#subject()} and {@link RecordedMail#body()} asserts on what a
 * recipient would actually read.
 *
 * <p>Thread-safe: an application under test may send from a request thread, a scheduler and a test
 * thread at once, and a double that lost a mail to a race would be debugged as a product bug.
 */
public final class RecordingMailer implements Mailer {

  private final TemplateRenderer renderer;
  private final List<RecordedMail> sent = new CopyOnWriteArrayList<>();

  private volatile MailException failure;

  public RecordingMailer(final TemplateRenderer renderer) {
    this.renderer = Objects.requireNonNull(renderer, "renderer must not be null");
  }

  @Override
  public void send(final Mail mail) {
    final MailException configured = failure;
    if (configured != null) {
      throw configured;
    }
    sent.add(new RecordedMail(mail, renderer.render(mail)));
  }

  /**
   * Make every subsequent {@code send} throw this.
   *
   * <p>{@link Mailer} throws and leaves the catching to the caller, which means a consumer's
   * decision — swallow this one, let that one travel — is real logic that deserves a test. Without
   * this there is no way to write it.
   */
  public void failWith(final MailException failure) {
    this.failure = Objects.requireNonNull(failure, "failure must not be null");
  }

  /** Undo {@link #failWith}; sends are recorded again. */
  public void stopFailing() {
    this.failure = null;
  }

  /** Everything recorded, oldest first. */
  public List<RecordedMail> sent() {
    return List.copyOf(sent);
  }

  public List<RecordedMail> to(final String recipient) {
    return sent.stream().filter(m -> m.recipient().equals(recipient)).toList();
  }

  public List<RecordedMail> ofTemplate(final String templateId) {
    return sent.stream().filter(m -> m.templateId().equals(templateId)).toList();
  }

  public Optional<RecordedMail> last() {
    return sent.isEmpty() ? Optional.empty() : Optional.of(sent.get(sent.size() - 1));
  }

  public Optional<RecordedMail> lastTo(final String recipient) {
    final List<RecordedMail> matching = to(recipient);
    return matching.isEmpty() ? Optional.empty() : Optional.of(matching.get(matching.size() - 1));
  }

  public int count() {
    return sent.size();
  }

  public boolean isEmpty() {
    return sent.isEmpty();
  }

  /** Between tests sharing one instance. Does not clear a {@link #failWith} setting. */
  public void clear() {
    sent.clear();
  }
}
