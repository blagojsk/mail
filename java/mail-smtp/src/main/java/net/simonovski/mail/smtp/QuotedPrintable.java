package net.simonovski.mail.smtp;

import java.io.ByteArrayOutputStream;

/**
 * Go's mime/quotedprintable Writer, byte for byte: 76-column lines, soft breaks, no Binary mode.
 */
final class QuotedPrintable {

  private static final int LINE_MAX_LEN = 76;
  private static final String UPPER_HEX = "0123456789ABCDEF";

  private final ByteArrayOutputStream out = new ByteArrayOutputStream();
  private final byte[] line = new byte[78];
  private int i;
  private boolean cr;

  private QuotedPrintable() {}

  static byte[] encode(final byte[] input) {
    final QuotedPrintable w = new QuotedPrintable();
    for (final byte raw : input) {
      final int b = raw & 0xff;
      if ((b >= '!' && b <= '~' && b != '=') || isWhitespace(b) || b == '\n' || b == '\r') {
        w.write(b);
      } else {
        w.encodeByte(b);
      }
    }
    w.checkLastByte();
    w.flush();
    return w.out.toByteArray();
  }

  private void write(final int b) {
    if (b == '\n' || b == '\r') {
      if (cr && b == '\n') {
        cr = false;
        return;
      }
      if (b == '\r') {
        cr = true;
      }
      checkLastByte();
      insertCrlf();
      return;
    }
    if (i == LINE_MAX_LEN - 1) {
      insertSoftLineBreak();
    }
    line[i++] = (byte) b;
    cr = false;
  }

  private void encodeByte(final int b) {
    if (LINE_MAX_LEN - 1 - i < 3) {
      insertSoftLineBreak();
    }
    line[i] = '=';
    line[i + 1] = (byte) UPPER_HEX.charAt(b >> 4);
    line[i + 2] = (byte) UPPER_HEX.charAt(b & 0x0f);
    i += 3;
  }

  private void checkLastByte() {
    if (i == 0) {
      return;
    }
    final int b = line[i - 1];
    if (isWhitespace(b)) {
      i--;
      encodeByte(b);
    }
  }

  private void insertSoftLineBreak() {
    line[i++] = '=';
    insertCrlf();
  }

  private void insertCrlf() {
    line[i] = '\r';
    line[i + 1] = '\n';
    i += 2;
    flush();
  }

  private void flush() {
    out.write(line, 0, i);
    i = 0;
  }

  private static boolean isWhitespace(final int b) {
    return b == ' ' || b == '\t';
  }
}
