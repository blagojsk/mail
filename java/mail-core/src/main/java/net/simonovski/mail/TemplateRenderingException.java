package net.simonovski.mail;

import java.util.Optional;

/**
 * The template was found and could not be turned into a message: a placeholder had no variable, or
 * a substituted value put a line break in the subject.
 *
 * <p>Both are programming errors surfaced at send time — the first because {@link TemplateRenderer}
 * refuses to substitute a blank, the second because a subject is one header line. See {@link
 * TemplateRenderer} for why neither is quietly tolerated.
 */
public final class TemplateRenderingException extends MailException {

  private final String templateId;
  private final String variableName;

  public TemplateRenderingException(
      final String templateId, final String variableName, final String message) {
    super(message);
    this.templateId = templateId;
    this.variableName = variableName;
  }

  public String templateId() {
    return templateId;
  }

  /** The placeholder that had no value — empty when the failure was not about one variable. */
  public Optional<String> variableName() {
    return Optional.ofNullable(variableName);
  }
}
