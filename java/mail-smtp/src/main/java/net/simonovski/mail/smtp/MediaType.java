package net.simonovski.mail.smtp;

import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.TreeMap;

/** The parts of Go's mime.ParseMediaType and mime.FormatMediaType the attachment headers use. */
final class MediaType {

  private MediaType() {}

  static Optional<Parsed> parse(final String value) {
    final int semicolon = value.indexOf(';');
    final String base =
        (semicolon < 0 ? value : value.substring(0, semicolon)).trim().toLowerCase(Locale.ROOT);
    if (!validType(base)) {
      return Optional.empty();
    }
    final Map<String, String> params = new TreeMap<>();
    String rest = semicolon < 0 ? "" : value.substring(semicolon);
    while (!rest.isEmpty()) {
      rest = rest.substring(1).stripLeading();
      if (rest.isEmpty()) {
        break;
      }
      final int eq = rest.indexOf('=');
      if (eq <= 0) {
        return rest.strip().isEmpty() ? Optional.of(new Parsed(base, params)) : Optional.empty();
      }
      final String key = rest.substring(0, eq).trim().toLowerCase(Locale.ROOT);
      if (!isToken(key) || key.contains("*")) {
        return Optional.empty();
      }
      String after = rest.substring(eq + 1).stripLeading();
      final String parsed;
      if (after.startsWith("\"")) {
        final StringBuilder sb = new StringBuilder();
        int i = 1;
        boolean closed = false;
        while (i < after.length()) {
          final char c = after.charAt(i++);
          if (c == '\\' && i < after.length()) {
            sb.append(after.charAt(i++));
          } else if (c == '"') {
            closed = true;
            break;
          } else {
            sb.append(c);
          }
        }
        if (!closed) {
          return Optional.empty();
        }
        parsed = sb.toString();
        after = after.substring(i);
      } else {
        int end = 0;
        while (end < after.length() && after.charAt(end) != ';' && after.charAt(end) != ' ') {
          end++;
        }
        parsed = after.substring(0, end);
        if (!isToken(parsed)) {
          return Optional.empty();
        }
        after = after.substring(end);
      }
      final String existing = params.put(key, parsed);
      if (existing != null && !existing.equals(parsed)) {
        return Optional.empty();
      }
      rest = after.stripLeading();
      if (!rest.isEmpty() && rest.charAt(0) != ';') {
        return Optional.empty();
      }
    }
    return Optional.of(new Parsed(base, params));
  }

  static String format(final String type, final Map<String, String> params) {
    final StringBuilder b = new StringBuilder();
    final int slash = type.indexOf('/');
    if (slash < 0) {
      if (!isToken(type)) {
        return "";
      }
      b.append(type.toLowerCase(Locale.ROOT));
    } else {
      final String major = type.substring(0, slash);
      final String sub = type.substring(slash + 1);
      if (!isToken(major) || !isToken(sub)) {
        return "";
      }
      b.append(major.toLowerCase(Locale.ROOT)).append('/').append(sub.toLowerCase(Locale.ROOT));
    }
    for (final Map.Entry<String, String> p : new TreeMap<>(params).entrySet()) {
      b.append("; ");
      if (!isToken(p.getKey())) {
        return "";
      }
      b.append(p.getKey().toLowerCase(Locale.ROOT));
      final byte[] value = p.getValue().getBytes(java.nio.charset.StandardCharsets.UTF_8);
      if (needsEncoding(value)) {
        b.append("*=utf-8''");
        for (final byte raw : value) {
          final int ch = raw & 0xff;
          if (ch <= ' ' || ch >= 0x7f || ch == '*' || ch == '\'' || ch == '%' || isTSpecial(ch)) {
            b.append('%').append(String.format("%02X", ch));
          } else {
            b.append((char) ch);
          }
        }
        continue;
      }
      b.append('=');
      if (isToken(p.getValue())) {
        b.append(p.getValue());
        continue;
      }
      b.append('"');
      for (final char c : p.getValue().toCharArray()) {
        if (c == '"' || c == '\\') {
          b.append('\\');
        }
        b.append(c);
      }
      b.append('"');
    }
    return b.toString();
  }

  private static boolean validType(final String type) {
    final int slash = type.indexOf('/');
    if (slash < 0) {
      return isToken(type);
    }
    return isToken(type.substring(0, slash)) && isToken(type.substring(slash + 1));
  }

  private static boolean needsEncoding(final byte[] value) {
    for (final byte raw : value) {
      final int b = raw & 0xff;
      if ((b < ' ' || b > '~') && b != '\t') {
        return true;
      }
    }
    return false;
  }

  private static boolean isToken(final String s) {
    return !s.isEmpty() && s.chars().allMatch(c -> c > ' ' && c < 0x7f && !isTSpecial(c));
  }

  private static boolean isTSpecial(final int c) {
    return "()<>@,;:\\\"/[]?=".indexOf(c) >= 0;
  }

  record Parsed(String type, Map<String, String> params) {}
}
