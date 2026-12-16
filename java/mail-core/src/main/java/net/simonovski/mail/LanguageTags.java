package net.simonovski.mail;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Optional;
import java.util.TreeMap;
import java.util.function.IntPredicate;

/**
 * A BCP 47 well-formedness check with case normalisation, the one rule the Go module applies: a tag
 * with any malformed subtag is refused whole, and grandfathered tags are not recognised.
 * Locale#forLanguageTag drops a malformed tail and keeps the rest, which would let "en-US-junk!"
 * through as "en-US".
 */
final class LanguageTags {

  private LanguageTags() {}

  static Optional<String> normalise(final String tag) {
    final String[] parts = tag.split("-", -1);
    if (!isAlpha(parts[0], 2, 8)) {
      return Optional.empty();
    }
    final List<String> out = new ArrayList<>();
    out.add(lower(parts[0]));
    int i = 1;
    for (int n = 0;
        n < 3 && i < parts.length && parts[0].length() <= 3 && isAlpha(parts[i], 3, 3);
        n++) {
      out.add(lower(parts[i]));
      i++;
    }
    if (i < parts.length && isAlpha(parts[i], 4, 4)) {
      out.add(parts[i].substring(0, 1).toUpperCase(Locale.ROOT) + lower(parts[i].substring(1)));
      i++;
    }
    if (i < parts.length && (isAlpha(parts[i], 2, 2) || isDigits(parts[i], 3, 3))) {
      out.add(parts[i].toUpperCase(Locale.ROOT));
      i++;
    }
    while (i < parts.length && isVariant(parts[i])) {
      out.add(lower(parts[i]));
      i++;
    }

    final TreeMap<String, String> extensions = new TreeMap<>();
    while (i < parts.length
        && parts[i].length() == 1
        && isAlnum(parts[i], 1, 1)
        && !parts[i].equalsIgnoreCase("x")) {
      final String singleton = lower(parts[i]);
      int j = i + 1;
      while (j < parts.length && isAlnum(parts[j], 2, 8)) {
        j++;
      }
      if (j == i + 1 || extensions.containsKey(singleton)) {
        return Optional.empty();
      }
      extensions.put(singleton, lower(String.join("-", List.of(parts).subList(i, j))));
      i = j;
    }
    out.addAll(extensions.values());

    if (i < parts.length && parts[i].equalsIgnoreCase("x")) {
      int j = i + 1;
      while (j < parts.length && isAlnum(parts[j], 1, 8)) {
        j++;
      }
      if (j == i + 1) {
        return Optional.empty();
      }
      out.add(lower(String.join("-", List.of(parts).subList(i, j))));
      i = j;
    }
    return i == parts.length ? Optional.of(String.join("-", out)) : Optional.empty();
  }

  private static boolean isVariant(final String s) {
    return isAlnum(s, 5, 8) || (s.length() == 4 && isDigit(s.charAt(0)) && isAlnum(s, 4, 4));
  }

  private static String lower(final String s) {
    return s.toLowerCase(Locale.ROOT);
  }

  private static boolean isAlpha(final String s, final int min, final int max) {
    return inRange(s, min, max, LanguageTags::isAlphaChar);
  }

  private static boolean isDigits(final String s, final int min, final int max) {
    return inRange(s, min, max, LanguageTags::isDigit);
  }

  private static boolean isAlnum(final String s, final int min, final int max) {
    return inRange(s, min, max, c -> isAlphaChar(c) || isDigit(c));
  }

  private static boolean inRange(
      final String s, final int min, final int max, final IntPredicate ok) {
    return s.length() >= min && s.length() <= max && s.chars().allMatch(ok);
  }

  private static boolean isAlphaChar(final int c) {
    return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z');
  }

  private static boolean isDigit(final int c) {
    return c >= '0' && c <= '9';
  }
}
