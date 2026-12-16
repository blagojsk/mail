package net.simonovski.mail.spring;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.time.Duration;
import java.util.Map;

/**
 * Go's {@code time.ParseDuration} grammar, plus the one rule the Go {@code config} package adds: a
 * bare integer is milliseconds. Spring's duration styles ({@code PT10S}, {@code 10d}) are refused,
 * as Go refuses them.
 */
final class GoDuration {

  private static final BigInteger LIMIT = BigInteger.ONE.shiftLeft(63);
  private static final long MAX_MILLIS = Long.MAX_VALUE / 1_000_000L;
  private static final Map<String, Long> UNITS =
      Map.of(
          "ns", 1L,
          "us", 1_000L,
          "µs", 1_000L,
          "μs", 1_000L,
          "ms", 1_000_000L,
          "s", 1_000_000_000L,
          "m", 60_000_000_000L,
          "h", 3_600_000_000_000L);

  private GoDuration() {}

  static Duration parse(final String value) {
    if (value.matches("[+-]?[0-9]+")) {
      try {
        final long millis = Long.parseLong(value);
        if (millis > MAX_MILLIS || millis < -MAX_MILLIS) {
          throw invalid(value);
        }
        return Duration.ofMillis(millis);
      } catch (final NumberFormatException ignored) {
        throw invalid(value);
      }
    }
    return parseGo(value);
  }

  private static Duration parseGo(final String value) {
    String s = value;
    boolean negative = false;
    if (!s.isEmpty() && (s.charAt(0) == '-' || s.charAt(0) == '+')) {
      negative = s.charAt(0) == '-';
      s = s.substring(1);
    }
    if (s.equals("0")) {
      return Duration.ZERO;
    }
    if (s.isEmpty()) {
      throw invalid(value);
    }
    BigInteger total = BigInteger.ZERO;
    while (!s.isEmpty()) {
      if (s.charAt(0) != '.' && !digit(s.charAt(0))) {
        throw invalid(value);
      }
      int i = 0;
      while (i < s.length() && digit(s.charAt(i))) {
        i++;
      }
      final boolean pre = i > 0;
      BigInteger whole = pre ? new BigInteger(s.substring(0, i)) : BigInteger.ZERO;
      if (whole.compareTo(LIMIT) > 0) {
        throw invalid(value);
      }
      s = s.substring(i);
      BigInteger fraction = BigInteger.ZERO;
      double scale = 1;
      boolean post = false;
      if (!s.isEmpty() && s.charAt(0) == '.') {
        s = s.substring(1);
        i = 0;
        boolean overflow = false;
        while (i < s.length() && digit(s.charAt(i))) {
          post = true;
          if (!overflow) {
            final BigInteger next =
                fraction.multiply(BigInteger.TEN).add(BigInteger.valueOf(s.charAt(i) - '0'));
            if (next.compareTo(LIMIT) > 0) {
              overflow = true;
            } else {
              fraction = next;
              scale *= 10;
            }
          }
          i++;
        }
        s = s.substring(i);
      }
      if (!pre && !post) {
        throw invalid(value);
      }
      i = 0;
      while (i < s.length() && s.charAt(i) != '.' && !digit(s.charAt(i))) {
        i++;
      }
      final Long unit = UNITS.get(s.substring(0, i));
      if (unit == null) {
        throw invalid(value);
      }
      s = s.substring(i);
      if (whole.compareTo(LIMIT.divide(BigInteger.valueOf(unit))) > 0) {
        throw invalid(value);
      }
      whole = whole.multiply(BigInteger.valueOf(unit));
      if (fraction.signum() > 0) {
        final double part = fraction.doubleValue() * ((double) unit / scale);
        whole = whole.add(new BigDecimal(part).toBigInteger());
        if (whole.compareTo(LIMIT) > 0) {
          throw invalid(value);
        }
      }
      total = total.add(whole);
      if (total.compareTo(LIMIT) > 0) {
        throw invalid(value);
      }
    }
    if (negative) {
      return Duration.ofNanos(total.negate().longValueExact());
    }
    if (total.compareTo(LIMIT) >= 0) {
      throw invalid(value);
    }
    return Duration.ofNanos(total.longValueExact());
  }

  private static boolean digit(final char c) {
    return c >= '0' && c <= '9';
  }

  private static IllegalArgumentException invalid(final String value) {
    return new IllegalArgumentException("not a Go duration: " + value);
  }
}
