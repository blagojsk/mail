package net.simonovski.mail.smtp;

import java.io.ByteArrayOutputStream;
import java.nio.charset.StandardCharsets;
import java.security.SecureRandom;
import java.time.ZonedDateTime;
import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.Base64;
import java.util.HexFormat;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.TreeMap;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import net.simonovski.mail.Attachment;
import net.simonovski.mail.RenderedMail;
import net.simonovski.mail.Sender;

/**
 * The bytes of the DATA command, written as the Go module writes them: the same headers in the same
 * order, the same transfer encodings, the same header folding and encoded words, the same multipart
 * layout. jakarta.mail only carries them, so a message is identical in both languages except for
 * the Message-ID, the Date and the multipart boundaries, which are random or clock-derived.
 */
final class WireMessage {

  private static final int MAX_LINE_LENGTH = 998;
  private static final int FOLD_AT = 76;
  private static final int MAX_CONTENT_LEN = 75 - "=?UTF-8?q?".length() - "?=".length();
  private static final int MAX_BASE64_LEN = MAX_CONTENT_LEN / 4 * 3;
  private static final DateTimeFormatter DATE =
      DateTimeFormatter.ofPattern("EEE, dd MMM yyyy HH:mm:ss Z", Locale.ENGLISH);
  private static final SecureRandom RANDOM = new SecureRandom();
  private static final Pattern SEGMENT = Pattern.compile(" +[^ ]+(?: +$)?");

  private WireMessage() {}

  /** The whole message; a malformed address is an {@link IllegalArgumentException}. */
  static byte[] build(
      final RenderedMail rendered,
      final String configuredFrom,
      final String configuredReplyTo,
      final ZonedDateTime now) {
    final String from = fromHeader(rendered, configuredFrom);
    final Address recipient = parseAddress(rendered.recipient(), "recipient");

    final List<String[]> headers = new ArrayList<>();
    headers.add(new String[] {"From", from});
    headers.add(new String[] {"To", format(recipient)});
    final String replyTo = rendered.hasReplyTo() ? rendered.replyTo() : configuredReplyTo;
    if (replyTo != null && !replyTo.isEmpty()) {
      final List<String> formatted = new ArrayList<>();
      parseAddressList(replyTo, "reply-to").forEach(a -> formatted.add(format(a)));
      headers.add(new String[] {"Reply-To", String.join(", ", formatted)});
    }
    headers.add(new String[] {"Subject", encodeHeaderText(rendered.subject())});
    headers.add(new String[] {"Message-ID", messageId(configuredFrom)});
    headers.add(new String[] {"Date", DATE.format(now)});
    headers.add(new String[] {"MIME-Version", "1.0"});

    final Part body = writeBody(rendered);
    final ByteArrayOutputStream out = new ByteArrayOutputStream();
    for (final String[] h : headers) {
      write(out, fold(h[0], h[1]) + "\r\n");
    }
    rendered.headers().forEach((name, value) -> write(out, foldExtra(name, value) + "\r\n"));
    body.headers().forEach(h -> write(out, fold(h[0], h[1]) + "\r\n"));
    write(out, "\r\n");
    out.writeBytes(body.body());
    return out.toByteArray();
  }

  /** The bare address of a configured From, which is what MAIL FROM carries. */
  static String envelopeAddress(final String configuredFrom) {
    try {
      return parseAddress(configuredFrom, "from").address();
    } catch (final IllegalArgumentException e) {
      return configuredFrom;
    }
  }

  static Address parseAddress(final String text, final String field) {
    final List<Address> all = parseAddressList(text, field);
    if (all.size() != 1) {
      throw new IllegalArgumentException(field + ": expected a single address in " + text);
    }
    return all.get(0);
  }

  static List<Address> parseAddressList(final String text, final String field) {
    final List<Address> out = new ArrayList<>();
    for (final String item : splitOutsideQuotes(text, ',')) {
      out.add(parseOne(item.trim(), field));
    }
    return out;
  }

  static byte[] wrapBase64(final byte[] data) {
    String encoded = Base64.getEncoder().encodeToString(data);
    final StringBuilder out = new StringBuilder();
    while (encoded.length() > 76) {
      out.append(encoded, 0, 76).append("\r\n");
      encoded = encoded.substring(76);
    }
    out.append(encoded).append("\r\n");
    return out.toString().getBytes(StandardCharsets.US_ASCII);
  }

  static String encodeHeaderText(final String text) {
    return needsEncoding(text) ? encodeWord(text) : text;
  }

  static String format(final Address address) {
    if (address.name().isEmpty()) {
      return address.address();
    }
    if (needsEncoding(address.name())) {
      return encodeWord(address.name()) + " <" + address.address() + ">";
    }
    return goString(address);
  }

  static String fold(final String name, final String value) {
    final StringBuilder out = new StringBuilder(name).append(':');
    int line = name.length() + 1;
    boolean first = true;
    for (final String chunk : value.split("\r\n ", -1)) {
      final boolean forced = !first;
      first = false;
      final String[] words = chunk.split(" ", -1);
      for (int i = 0; i < words.length; i++) {
        final String word = words[i];
        if ((forced && i == 0) || (line > 1 && line + 1 + word.length() > FOLD_AT)) {
          out.append("\r\n ");
          line = 1;
        } else {
          out.append(' ');
          line++;
        }
        out.append(word);
        line += word.length();
      }
    }
    return out.toString();
  }

  static ZonedDateTime now() {
    return ZonedDateTime.now();
  }

  private static List<String> splitOutsideQuotes(final String text, final char separator) {
    final List<String> parts = new ArrayList<>();
    final StringBuilder current = new StringBuilder();
    boolean quoted = false;
    boolean escaped = false;
    for (int i = 0; i < text.length(); i++) {
      final char c = text.charAt(i);
      if (escaped) {
        escaped = false;
      } else if (quoted && c == '\\') {
        escaped = true;
      } else if (c == '"') {
        quoted = !quoted;
      } else if (c == separator && !quoted) {
        parts.add(current.toString());
        current.setLength(0);
        continue;
      }
      current.append(c);
    }
    parts.add(current.toString());
    return parts;
  }

  private static Address parseOne(final String item, final String field) {
    if (item.isEmpty()) {
      throw new IllegalArgumentException(field + ": no address");
    }
    final int open = item.lastIndexOf('<');
    final String address;
    String name = "";
    if (open >= 0) {
      final int close = item.indexOf('>', open);
      if (close < 0 || !item.substring(close + 1).isBlank()) {
        throw new IllegalArgumentException(field + ": malformed address " + item);
      }
      address = item.substring(open + 1, close).trim();
      name = unquote(item.substring(0, open).trim(), field);
    } else {
      address = item;
    }
    final int at = address.lastIndexOf('@');
    if (at <= 0 || at == address.length() - 1 || !validAddressText(address)) {
      throw new IllegalArgumentException(field + ": malformed address " + item);
    }
    return new Address(name, address);
  }

  private static boolean validAddressText(final String address) {
    for (int i = 0; i < address.length(); i++) {
      final char c = address.charAt(i);
      if (c <= ' ' || c == '<' || c == '>' || c == ',' || c == ';' || c == '"' || c == '\\') {
        return false;
      }
    }
    return true;
  }

  private static String unquote(final String name, final String field) {
    if (name.length() >= 2 && name.startsWith("\"") && name.endsWith("\"")) {
      final StringBuilder out = new StringBuilder();
      for (int i = 1; i < name.length() - 1; i++) {
        char c = name.charAt(i);
        if (c == '\\' && i + 1 < name.length() - 1) {
          c = name.charAt(++i);
        }
        out.append(c);
      }
      return out.toString();
    }
    if (name.indexOf('"') >= 0) {
      throw new IllegalArgumentException(field + ": malformed display name " + name);
    }
    return name;
  }

  private static String fromHeader(final RenderedMail rendered, final String configuredFrom) {
    if (rendered.hasSender()) {
      final Sender sender = rendered.sender();
      return format(new Address(sender.name() == null ? "" : sender.name(), sender.email()));
    }
    return format(parseAddress(configuredFrom, "from"));
  }

  private static Part writeBody(final RenderedMail rendered) {
    if (!rendered.hasAttachments()) {
      return bodyPart(rendered);
    }
    final ByteArrayOutputStream buffer = new ByteArrayOutputStream();
    final String boundary = boundary();
    final Writer writer = new Writer(buffer, boundary);
    writer.add(bodyPart(rendered));
    for (final Attachment attachment : rendered.attachments()) {
      writer.add(attachmentPart(attachment));
    }
    writer.close();
    return new Part(
        List.<String[]>of(new String[] {"Content-Type", "multipart/mixed; boundary=" + boundary}),
        buffer.toByteArray());
  }

  private static Part bodyPart(final RenderedMail rendered) {
    if (!rendered.hasHtmlBody()) {
      return textPart("plain", rendered.body());
    }
    final ByteArrayOutputStream buffer = new ByteArrayOutputStream();
    final String boundary = boundary();
    final Writer writer = new Writer(buffer, boundary);
    writer.add(textPart("plain", rendered.body()));
    writer.add(textPart("html", rendered.htmlBody()));
    writer.close();
    return new Part(
        List.<String[]>of(
            new String[] {"Content-Type", "multipart/alternative; boundary=" + boundary}),
        buffer.toByteArray());
  }

  private static Part textPart(final String subtype, final String text) {
    final byte[] canonical = canonicalNewlines(text).getBytes(StandardCharsets.UTF_8);
    final String encoding;
    final byte[] body;
    int ascii = 0;
    int nonAscii = 0;
    boolean longLine = false;
    int line = 0;
    for (final byte raw : canonical) {
      final int b = raw & 0xff;
      if (b == '\r' || b == '\n') {
        line = 0;
        ascii++;
        continue;
      }
      if (++line > MAX_LINE_LENGTH) {
        longLine = true;
      }
      if (b >= 0x7f || (b < ' ' && b != '\t')) {
        nonAscii++;
      } else {
        ascii++;
      }
    }
    if (nonAscii == 0 && !longLine) {
      encoding = "7bit";
      body = canonical;
    } else if (ascii > nonAscii) {
      encoding = "quoted-printable";
      body = QuotedPrintable.encode(canonical);
    } else {
      encoding = "base64";
      body = wrapBase64(canonical);
    }
    return new Part(
        List.of(
            new String[] {"Content-Type", "text/" + subtype + "; charset=UTF-8"},
            new String[] {"Content-Transfer-Encoding", encoding}),
        body);
  }

  private static Part attachmentPart(final Attachment attachment) {
    String contentType = attachment.contentType();
    final Optional<MediaType.Parsed> parsed = MediaType.parse(contentType);
    if (parsed.isPresent()) {
      final TreeMap<String, String> params = new TreeMap<>(parsed.get().params());
      params.put("name", attachment.filename());
      final String formatted = MediaType.format(parsed.get().type(), params);
      if (!formatted.isEmpty()) {
        contentType = formatted;
      }
    }
    final String disposition =
        MediaType.format("attachment", Map.of("filename", attachment.filename()));
    return new Part(
        List.of(
            new String[] {"Content-Type", contentType},
            new String[] {"Content-Disposition", disposition},
            new String[] {"Content-Transfer-Encoding", "base64"}),
        wrapBase64(attachment.content()));
  }

  private static String boundary() {
    final byte[] random = new byte[30];
    RANDOM.nextBytes(random);
    return HexFormat.of().formatHex(random);
  }

  private static String canonicalNewlines(final String text) {
    return text.replace("\r\n", "\n").replace("\r", "\n").replace("\n", "\r\n");
  }

  private static boolean needsEncoding(final String text) {
    return text.codePoints().anyMatch(c -> (c < ' ' || c > '~') && c != '\t');
  }

  private static String encodeWord(final String text) {
    int ascii = 0;
    int nonAscii = 0;
    for (final int r : text.codePoints().toArray()) {
      if (r >= 0x7f || (r < ' ' && r != '\t')) {
        nonAscii++;
      } else {
        ascii++;
      }
    }
    return ascii > nonAscii ? qEncode(text) : bEncode(text);
  }

  private static String bEncode(final String text) {
    final StringBuilder buf = new StringBuilder("=?UTF-8?b?");
    final byte[] bytes = text.getBytes(StandardCharsets.UTF_8);
    if ((bytes.length + 2) / 3 * 4 <= MAX_CONTENT_LEN) {
      buf.append(Base64.getEncoder().encodeToString(bytes));
      return buf.append("?=").toString();
    }
    int currentLen = 0;
    int last = 0;
    for (int i = 0; i < bytes.length; ) {
      final int runeLen = utf8Length(bytes[i]);
      if (currentLen + runeLen <= MAX_BASE64_LEN) {
        currentLen += runeLen;
      } else {
        buf.append(Base64.getEncoder().encodeToString(slice(bytes, last, i)));
        buf.append("?= =?UTF-8?b?");
        last = i;
        currentLen = runeLen;
      }
      i += runeLen;
    }
    buf.append(Base64.getEncoder().encodeToString(slice(bytes, last, bytes.length)));
    return buf.append("?=").toString();
  }

  private static String qEncode(final String text) {
    final StringBuilder buf = new StringBuilder("=?UTF-8?q?");
    final byte[] bytes = text.getBytes(StandardCharsets.UTF_8);
    int currentLen = 0;
    for (int i = 0; i < bytes.length; ) {
      final int b = bytes[i] & 0xff;
      final int runeLen;
      final int encLen;
      if (b >= ' ' && b <= '~' && b != '=' && b != '?' && b != '_') {
        runeLen = 1;
        encLen = 1;
      } else {
        runeLen = utf8Length(bytes[i]);
        encLen = 3 * runeLen;
      }
      if (currentLen + encLen > MAX_CONTENT_LEN) {
        buf.append("?= =?UTF-8?q?");
        currentLen = 0;
      }
      for (int j = i; j < i + runeLen && j < bytes.length; j++) {
        final int c = bytes[j] & 0xff;
        if (c == ' ') {
          buf.append('_');
        } else if (c >= '!' && c <= '~' && c != '=' && c != '?' && c != '_') {
          buf.append((char) c);
        } else {
          buf.append('=').append(String.format("%02X", c));
        }
      }
      currentLen += encLen;
      i += runeLen;
    }
    return buf.append("?=").toString();
  }

  private static byte[] slice(final byte[] bytes, final int from, final int to) {
    final byte[] out = new byte[to - from];
    System.arraycopy(bytes, from, out, 0, out.length);
    return out;
  }

  private static int utf8Length(final byte lead) {
    final int b = lead & 0xff;
    if (b < 0x80) {
      return 1;
    }
    if (b >= 0xf0) {
      return 4;
    }
    if (b >= 0xe0) {
      return 3;
    }
    return b >= 0xc0 ? 2 : 1;
  }

  /** net/mail Address.String for an address whose name is printable ASCII. */
  private static String goString(final Address a) {
    final int at = a.address().lastIndexOf('@');
    String local = at < 0 ? a.address() : a.address().substring(0, at);
    final String domain = at < 0 ? "" : a.address().substring(at + 1);
    boolean quoteLocal = false;
    final int[] points = local.codePoints().toArray();
    for (int i = 0; i < points.length; i++) {
      final int r = points[i];
      if (isAtext(r)) {
        continue;
      }
      if (r == '.' && i > 0 && points[i - 1] != '.' && i < points.length - 1) {
        continue;
      }
      quoteLocal = true;
      break;
    }
    if (quoteLocal) {
      local = quote(local);
    }
    return quote(a.name()) + " <" + local + "@" + domain + ">";
  }

  private static boolean isVchar(final int r) {
    return (r >= '!' && r <= '~') || r >= 0x80;
  }

  private static boolean isAtext(final int r) {
    return "()<>[]:;@\\,\".".indexOf(r) < 0 && isVchar(r);
  }

  private static String quote(final String s) {
    final StringBuilder b = new StringBuilder("\"");
    s.codePoints()
        .forEach(
            r -> {
              if (isVchar(r) && r != '\\' && r != '"') {
                b.appendCodePoint(r);
              } else if (r == ' ' || r == '\t') {
                b.append((char) r);
              } else if (isVchar(r)) {
                b.append('\\').appendCodePoint(r);
              }
            });
    return b.append('"').toString();
  }

  private static String messageId(final String from) {
    final byte[] random = new byte[16];
    RANDOM.nextBytes(random);
    String domain = "localhost";
    try {
      final String address = parseAddress(from, "from").address();
      final int at = address.lastIndexOf('@');
      if (at >= 0) {
        domain = address.substring(at + 1);
      }
    } catch (final IllegalArgumentException ignored) {
      // the unparseable From fails the whole build elsewhere; the id only needs a domain
    }
    return "<" + HexFormat.of().formatHex(random) + "@" + domain + ">";
  }

  // A caller's value arrives byte for byte: a fold only puts a CRLF before spaces already there,
  // and never leaves a line of spaces alone, which fold() would for a run of them.
  private static String foldExtra(final String name, final String value) {
    final StringBuilder out = new StringBuilder(name).append(':');
    int line = out.length();
    final Matcher segments = SEGMENT.matcher(" " + value);
    while (segments.find()) {
      final String segment = segments.group();
      if (line + segment.length() > FOLD_AT) {
        out.append("\r\n");
        line = 0;
      }
      out.append(segment);
      line += segment.length();
    }
    return out.toString();
  }

  private static void write(final ByteArrayOutputStream out, final String text) {
    out.writeBytes(text.getBytes(StandardCharsets.UTF_8));
  }

  record Address(String name, String address) {}

  record Part(List<String[]> headers, byte[] body) {}

  private static final class Writer {
    private final ByteArrayOutputStream out;
    private final String boundary;
    private boolean any;

    Writer(final ByteArrayOutputStream out, final String boundary) {
      this.out = out;
      this.boundary = boundary;
    }

    void add(final Part part) {
      write(out, (any ? "\r\n--" : "--") + boundary + "\r\n");
      part.headers().stream()
          .sorted(java.util.Comparator.comparing(h -> h[0]))
          .forEach(h -> write(out, h[0] + ": " + h[1] + "\r\n"));
      write(out, "\r\n");
      out.writeBytes(part.body());
      any = true;
    }

    void close() {
      write(out, "\r\n--" + boundary + "--\r\n");
    }
  }
}
