package net.simonovski.mail;

import java.util.Collections;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.regex.Pattern;

/** The rule for a caller's own header fields, shared by {@link Mail} and {@link RenderedMail}. */
final class ExtraHeaders {

  // RFC 5322 section 2.1.1, without the CRLF.
  private static final int MAX_LINE_LENGTH = 998;

  // What the SMTP writer can put on a line of its own: a run of spaces and the word after it,
  // trailing spaces staying with the last word, since a line of only spaces is not allowed.
  private static final Pattern SEGMENT = Pattern.compile(" +[^ ]+(?: +$)?");

  private static final Set<String> WRITTEN_BY_THE_LIBRARY =
      Set.of(
          "from",
          "to",
          "cc",
          "bcc",
          "sender",
          "reply-to",
          "subject",
          "date",
          "message-id",
          "mime-version");

  private ExtraHeaders() {}

  static Map<String, String> copy(final Map<String, String> headers) {
    Objects.requireNonNull(headers, "headers must not be null (use Map.of() for none)");
    final Map<String, String> copy = new LinkedHashMap<>();
    final Set<String> seen = new HashSet<>();
    headers.forEach(
        (name, value) -> {
          final String lower = name(name);
          if (!seen.add(lower)) {
            throw new IllegalArgumentException("header " + name + " is repeated");
          }
          copy.put(name, value(name, value));
        });
    return Collections.unmodifiableMap(copy);
  }

  /** The name lower-cased, once it is known to be one the caller may set. */
  private static String name(final String name) {
    Objects.requireNonNull(name, "a header name must not be null");
    if (name.isEmpty() || !name.chars().allMatch(c -> c > ' ' && c <= '~' && c != ':')) {
      throw new IllegalArgumentException(
          "a header name must be printable US-ASCII without a colon or a space");
    }
    if (name.length() >= MAX_LINE_LENGTH) {
      throw new IllegalArgumentException("a header name must fit on one line");
    }
    final String lower = name.toLowerCase(Locale.ROOT);
    if (WRITTEN_BY_THE_LIBRARY.contains(lower) || lower.startsWith("content-")) {
      throw new IllegalArgumentException("header " + name + " is written by the library");
    }
    return lower;
  }

  // The value is never quoted back: an unsubscribe URL usually carries a token.
  private static String value(final String name, final String value) {
    Objects.requireNonNull(value, "header " + name + " must not have a null value");
    if (value.isBlank()) {
      throw new IllegalArgumentException("header " + name + " must not be blank");
    }
    if (!value.chars().allMatch(c -> c >= ' ' && c <= '~')) {
      throw new IllegalArgumentException(
          "header "
              + name
              + " must be printable US-ASCII, with no line break or control character");
    }
    if (SEGMENT
        .matcher(" " + value)
        .results()
        .anyMatch(s -> s.group().length() > MAX_LINE_LENGTH)) {
      throw new IllegalArgumentException(
          "header " + name + " cannot be folded into lines of " + MAX_LINE_LENGTH + " characters");
    }
    return value;
  }
}
