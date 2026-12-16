package net.simonovski.mail;

/**
 * The {@link TemplateCatalog} had nothing for this {@code (templateId, locale)}, after whatever
 * fallback chain it applies.
 *
 * <p>This library adds no fallback of its own — see {@link TemplateCatalog}. If a consumer wants
 * "any language rather than nothing", that belongs in their {@code resolve}, where the choice is
 * visible and testable, not in a transport that would quietly send a message in a language the
 * recipient did not ask for.
 */
public final class TemplateNotFoundException extends MailException {

  private final String templateId;
  private final String locale;

  public TemplateNotFoundException(final String templateId, final String locale) {
    super(
        "no template '"
            + templateId
            + "' for locale '"
            + locale
            + "' — the catalogue resolved nothing, and this library adds no fallback");
    this.templateId = templateId;
    this.locale = locale;
  }

  public String templateId() {
    return templateId;
  }

  public String locale() {
    return locale;
  }
}
