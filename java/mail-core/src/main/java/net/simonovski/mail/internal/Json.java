package net.simonovski.mail.internal;

/**
 * NOT API. An internal detail of the Brevo and Resend body writers, in this package because a JSON
 * library is not what a fixed, handful-of-fields document calls for.
 *
 * <p>{@link net.simonovski.mail.brevo.BrevoApiMailer} and {@link
 * net.simonovski.mail.resend.ResendApiMailer} each send a request body of a shape this library
 * defines, controls end to end, and never parses back — Brevo's {@code sender}, {@code to}, {@code
 * replyTo}, {@code subject}, {@code textContent}; Resend's {@code from}, {@code to}, {@code
 * reply_to}, {@code subject}, {@code text}; both with an optional HTML field and an optional
 * attachments array. A real JSON library earns its dependency weight handling arbitrary trees,
 * streaming, and round-tripping; none of that is in play for a handful of string fields written
 * once and thrown at an HTTP client. Pulling one in would cost every consumer of `mail` a
 * transitive dependency — the thing the module's zero-mandatory-dependency promise exists to avoid
 * — to escape a handful of characters this class already escapes correctly.
 *
 * <p>Escaping follows RFC 8259 section 7: the five short escapes, a lower-case four-hex-digit
 * Unicode escape for any other character below {@code 0x20}, and everything else passed through
 * literally, a lone surrogate (which UTF-8 cannot carry) becoming U+FFFD as in the Go module —
 * including Cyrillic and any other non-ASCII text, which is legal inside a JSON string and reaches
 * Brevo correctly because the request body is written as UTF-8.
 */
public final class Json {

  private Json() {}

  /** The quoted, escaped literal for {@code value} — {@code "like this"}, with the quotes. */
  public static String string(final String value) {
    final StringBuilder out = new StringBuilder();
    appendString(out, value);
    return out.toString();
  }

  /** Same as {@link #string(String)}, appended to a buffer already building a larger document. */
  public static void appendString(final StringBuilder out, final String value) {
    out.append('"');
    for (int i = 0; i < value.length(); i++) {
      final char c = value.charAt(i);
      if (Character.isSurrogate(c)) {
        if (Character.isHighSurrogate(c)
            && i + 1 < value.length()
            && Character.isLowSurrogate(value.charAt(i + 1))) {
          out.append(c).append(value.charAt(++i));
        } else {
          out.append('\uFFFD');
        }
        continue;
      }
      switch (c) {
        case '"' -> out.append("\\\"");
        case '\\' -> out.append("\\\\");
        case '\b' -> out.append("\\b");
        case '\f' -> out.append("\\f");
        case '\n' -> out.append("\\n");
        case '\r' -> out.append("\\r");
        case '\t' -> out.append("\\t");
        default -> {
          if (c < 0x20) {
            out.append(String.format("\\u%04x", (int) c));
          } else {
            out.append(c);
          }
        }
      }
    }
    out.append('"');
  }
}
