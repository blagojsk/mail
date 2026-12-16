package net.simonovski.mail.internal;

/**
 * NOT API. The escaping {@link net.simonovski.mail.TemplateRenderer} applies to every value it
 * substitutes into a template's HTML body.
 *
 * <p>A variable is data. It is a customer's name, an address they typed, a note they wrote — and in
 * an HTML body, unescaped data is markup: {@code <b>} changes the rendering, {@code <a href=...>}
 * adds a link the template author never wrote, and a value ending a quoted attribute rewrites the
 * element around it. The template author writes the markup; the renderer writes text into it, and
 * this is what keeps those two things apart.
 *
 * <p>Five characters, which is the set that covers both element content and quoted attribute
 * values: {@code &} first (or it would double-escape the escapes that follow), then {@code <},
 * {@code >}, {@code "} and {@code '}. The apostrophe is written {@code &#39;} rather than {@code
 * &apos;} because the named form is XHTML's and not every HTML client resolves it, while the
 * numeric one is universal.
 */
public final class Html {

  private Html() {}

  /** {@code value} with the five markup characters replaced by their entities. */
  public static String escape(final String value) {
    final StringBuilder out = new StringBuilder(value.length());
    for (int i = 0; i < value.length(); i++) {
      final char c = value.charAt(i);
      switch (c) {
        case '&' -> out.append("&amp;");
        case '<' -> out.append("&lt;");
        case '>' -> out.append("&gt;");
        case '"' -> out.append("&quot;");
        case '\'' -> out.append("&#39;");
        default -> out.append(c);
      }
    }
    return out.toString();
  }
}
