package net.simonovski.mail;

import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.TreeSet;
import java.util.function.UnaryOperator;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import net.simonovski.mail.internal.Html;

/**
 * Resolves a {@link Mail} against a {@link TemplateCatalog} and substitutes its variables.
 *
 * <h2>The syntax</h2>
 *
 * <p>{@code {{name}}} — exactly that, with no spaces inside the braces. Names are letters, digits,
 * {@code _}, {@code .} and {@code -}. One spelling per placeholder, so a template cannot contain
 * {@code {{ name }}} and {@code {{name}}} and mean the same thing while only one of them resolves.
 *
 * <p>Substitution is single-pass: a variable whose VALUE contains {@code {{other}}} is inserted
 * literally and never re-scanned. A value is data — often typed by a user — and data that can name
 * another variable is a way to read one that was not meant for this message.
 *
 * <h2>Strictness</h2>
 *
 * <p><strong>A placeholder with no matching variable throws.</strong> The alternative, substituting
 * an empty string, produces a mail that is delivered, permanent, and wrong in a way nobody sees: an
 * order confirmation reading "Total: " goes out looking fine to every automated check and is
 * noticed by the customer. A template naming a variable its caller does not supply is a programming
 * error, and the honest place for it is the sender's stack trace.
 *
 * <p>Variables supplied but never referenced are fine, silently. One map often serves several
 * templates and several languages, and forcing a caller to trim it per template buys nothing.
 *
 * <p>To pin the agreement the other way — that a template needs exactly what a consumer supplies —
 * assert on {@link #requiredVariables(MailTemplate)} in a test. That is what it is for: it turns
 * "somebody will notice in production" into a failing build.
 *
 * <h2>The HTML body escapes what it substitutes</h2>
 *
 * <p>A template's {@link MailTemplate#htmlBody()} is substituted from the same variables as its
 * text body, by the same strict rules — but every value going into it is HTML-escaped first. A
 * variable is data and the template author writes the markup; a value that could close a tag or
 * open a link would otherwise let whoever typed it write markup instead. The subject and the text
 * body are substituted verbatim, because neither is markup.
 */
public final class TemplateRenderer {

  private static final Pattern PLACEHOLDER = Pattern.compile("\\{\\{([A-Za-z0-9_.-]+)}}");

  /**
   * The subject and the text body are not markup, so a value goes into them exactly as supplied.
   */
  private static final UnaryOperator<String> VERBATIM = UnaryOperator.identity();

  private final TemplateCatalog catalog;

  public TemplateRenderer(final TemplateCatalog catalog) {
    this.catalog = Objects.requireNonNull(catalog, "catalog must not be null");
  }

  /**
   * @throws TemplateNotFoundException if the catalogue has nothing for this id and locale
   * @throws TemplateRenderingException if a placeholder has no variable, or a substituted value put
   *     a line break in the subject
   */
  public RenderedMail render(final Mail mail) {
    Objects.requireNonNull(mail, "mail must not be null");
    final MailTemplate template = require(mail.templateId(), mail.locale());
    final String subject = substitute(template.subject(), mail, "subject", VERBATIM);
    final String body = substitute(template.body(), mail, "body", VERBATIM);
    final String htmlBody =
        template.hasHtmlBody()
            ? substitute(template.htmlBody(), mail, "HTML body", Html::escape)
            : null;
    // The template's own subject was checked for line breaks when it was constructed; this
    // catches the one a variable's value carried in, which is the case no review of the
    // catalogue could have found.
    if (subject.indexOf('\n') >= 0 || subject.indexOf('\r') >= 0) {
      throw new TemplateRenderingException(
          mail.templateId(),
          null,
          "a substituted value put a line break in the subject of template '"
              + mail.templateId()
              + "' — a subject is one header line, and a break in it injects headers");
    }
    return new RenderedMail(
        mail.recipient(),
        subject,
        body,
        htmlBody,
        mail.replyTo(),
        mail.sender(),
        mail.attachments(),
        mail.headers());
  }

  /**
   * Every variable name this template's subject and bodies reference, in the order they first
   * appear.
   *
   * <p>For consumer tests: assert that what a call site supplies matches this, and a template
   * edited to name a new variable fails the build instead of failing at the moment the mail is sent
   * for real.
   */
  public static Set<String> requiredVariables(final MailTemplate template) {
    Objects.requireNonNull(template, "template must not be null");
    final Set<String> names = new LinkedHashSet<>();
    collect(template.subject(), names);
    collect(template.body(), names);
    if (template.hasHtmlBody()) {
      collect(template.htmlBody(), names);
    }
    return Collections.unmodifiableSet(names);
  }

  /**
   * The same, for a template this renderer's catalogue holds.
   *
   * @throws TemplateNotFoundException if the catalogue has nothing for this id and locale
   */
  public Set<String> requiredVariables(final String templateId, final String locale) {
    return requiredVariables(require(templateId, locale));
  }

  /**
   * The catalogue's answer, or the one refusal this library makes on its behalf. Fallback belongs
   * to the catalogue (see {@link TemplateCatalog}); an empty answer is final here.
   */
  private MailTemplate require(final String templateId, final String locale) {
    return catalog
        .resolve(templateId, locale)
        .orElseThrow(() -> new TemplateNotFoundException(templateId, locale));
  }

  private static void collect(final String text, final Set<String> into) {
    final Matcher matcher = PLACEHOLDER.matcher(text);
    while (matcher.find()) {
      into.add(matcher.group(1));
    }
  }

  private String substitute(
      final String text, final Mail mail, final String part, final UnaryOperator<String> escape) {
    final Map<String, String> variables = mail.variables();
    final Matcher matcher = PLACEHOLDER.matcher(text);
    final StringBuilder out = new StringBuilder();
    while (matcher.find()) {
      final String name = matcher.group(1);
      final String value = variables.get(name);
      if (value == null) {
        throw new TemplateRenderingException(
            mail.templateId(),
            name,
            "template '"
                + mail.templateId()
                + "' ("
                + mail.locale()
                + ") references {{"
                + name
                + "}} in its "
                + part
                + ", which was not supplied; supplied: "
                + new TreeSet<>(variables.keySet()));
      }
      // quoteReplacement, because a value containing $ or \ is a customer's text, not a
      // backreference into the pattern that matched the placeholder. Escaping runs first: it
      // is the value that is data, and the markup around it is the template author's.
      matcher.appendReplacement(out, Matcher.quoteReplacement(escape.apply(value)));
    }
    matcher.appendTail(out);
    return out.toString();
  }
}
