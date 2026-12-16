package net.simonovski.mail;

import java.util.Map;
import java.util.Optional;

/**
 * Test-only helpers shared across this package's suites.
 *
 * <p>Kept to two things: building a {@link TemplateCatalog} out of a small fixed map (every {@link
 * TemplateRenderer} test needs one, and a lambda inline at each call site would drown the actual
 * assertion in boilerplate), and a {@link Mail} factory with a fixed, valid recipient so a test
 * about rendering does not also have to spell out an address.
 */
final class Templates {

  private Templates() {}

  static final String RECIPIENT = "recipient@example.com";

  /** A catalogue holding exactly one (templateId, locale) pair. */
  static TemplateCatalog singleton(
      final String templateId, final String locale, final MailTemplate template) {
    return (id, loc) ->
        id.equals(templateId) && loc.equals(locale) ? Optional.of(template) : Optional.empty();
  }

  static Mail mail(
      final String templateId, final String locale, final Map<String, String> variables) {
    return Mail.of(RECIPIENT, locale, templateId, variables);
  }
}
