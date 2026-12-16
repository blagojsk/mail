package net.simonovski.mail;

import java.util.Optional;

/**
 * The consumer's own store of message text: {@code (templateId, locale)} in, a {@link MailTemplate}
 * out.
 *
 * <p>Implementing this is the one thing a consumer must do to use this library, and that is the
 * point. Wording, tone, legal phrasing and which languages exist at all are product decisions with
 * a product's release cadence; a library holding them would need a version bump and two dependency
 * updates before either product could fix a typo.
 *
 * <h2>Fallback is yours, and the library does none</h2>
 *
 * <p>{@code resolve} is the ONLY place a language chain exists. One product may fall back from a
 * regional tag to its base language, another from every language to a single authoritative one, a
 * third not at all because a missing translation must fail loudly before release. This library
 * cannot pick for them and does not try: an empty {@link Optional} is a {@link
 * TemplateNotFoundException}, never a guess and never a substitute language.
 *
 * <p>No language is named anywhere in this library, deliberately — there is no default locale, no
 * "English is the fallback", and no built-in ordering of tags.
 *
 * <p>{@code locale} arrives normalised by {@link Mail} (BCP 47, case-normalised through {@link
 * java.util.Locale}), so an implementation may compare tags directly.
 *
 * <p>Implementations must be thread-safe; a mailer holds one for its lifetime.
 */
@FunctionalInterface
public interface TemplateCatalog {

  /**
   * @return the template, or an empty {@link Optional} if this catalogue has nothing for this
   *     combination — including after whatever fallback chain the implementation applies
   */
  Optional<MailTemplate> resolve(String templateId, String locale);
}
