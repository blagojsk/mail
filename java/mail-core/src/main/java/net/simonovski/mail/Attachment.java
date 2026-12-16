package net.simonovski.mail;

import java.util.Arrays;
import java.util.Objects;

/**
 * One file travelling with a {@link Mail}: a name the recipient sees, a media type, and the bytes.
 *
 * <p>Bytes, deliberately — not a {@code File}, not a {@code Path}, not an {@code InputStream}. A
 * path would make this library read a filesystem it knows nothing about, at a moment it does not
 * choose, and a stream would make an {@link Attachment} single-use and impossible to hand to two
 * transports or to assert on twice in a test. The caller has already decided where the content came
 * from; this record only carries it.
 *
 * <p>The content is copied on the way in and on the way out, so an array a caller keeps a reference
 * to cannot change what a transport sends.
 *
 * <p><strong>There is no size limit here.</strong> Every provider has one and they differ; the
 * consumer knows which provider it configured and what its own users may upload, so refusing at a
 * number this library invented would be a guess enforced in the wrong place. A provider that says
 * no says so as a {@link MailTransportException}.
 *
 * @param filename the name the recipient's client shows, at most 255 characters. No {@code CR} or
 *     {@code LF} (they would end the MIME header carrying it) and no {@code /} or {@code \} (a path
 *     is not a filename, and a recipient's client may treat one as one)
 * @param contentType the media type, {@code application/pdf} and the like; no {@code CR} or {@code
 *     LF}, for the same reason
 * @param content the bytes, never empty — an attachment nobody can open is a bug, not a file
 */
public record Attachment(String filename, String contentType, byte[] content) {

  private static final int MAX_FILENAME_LENGTH = 255;

  public Attachment {
    content = copyOfContent(content);
    filename = filename(filename);
    contentType = headerValue(contentType, "contentType");
  }

  /** A copy: the array this record holds is never handed out. */
  @Override
  public byte[] content() {
    return content.clone();
  }

  /** The size in bytes, which is what a caller checking a provider's limit actually wants. */
  public int size() {
    return content.length;
  }

  /**
   * Value equality, including the bytes. The record-generated version would compare the content
   * array by identity, so two attachments carrying the same file would be unequal — surprising for
   * a record, and wrong in exactly the assertion a consumer's test would write.
   */
  @Override
  public boolean equals(final Object other) {
    return other instanceof Attachment attachment
        && filename.equals(attachment.filename)
        && contentType.equals(attachment.contentType)
        && Arrays.equals(content, attachment.content);
  }

  @Override
  public int hashCode() {
    return Objects.hash(filename, contentType, Arrays.hashCode(content));
  }

  /**
   * The size, never the bytes. An attachment is often a document about a person, and a record's
   * generated {@code toString} would put whatever it holds into any log line that prints it.
   */
  @Override
  public String toString() {
    return "Attachment[filename="
        + filename
        + ", contentType="
        + contentType
        + ", size="
        + content.length
        + " bytes]";
  }

  private static byte[] copyOfContent(final byte[] content) {
    Objects.requireNonNull(content, "content must not be null");
    if (content.length == 0) {
      throw new IllegalArgumentException("content must not be empty");
    }
    return content.clone();
  }

  private static String filename(final String filename) {
    final String value = headerValue(filename, "filename");
    if (value.codePointCount(0, value.length()) > MAX_FILENAME_LENGTH) {
      throw new IllegalArgumentException(
          "filename must be at most "
              + MAX_FILENAME_LENGTH
              + " characters, was: "
              + value.codePointCount(0, value.length()));
    }
    if (value.indexOf('/') >= 0 || value.indexOf('\\') >= 0) {
      throw new IllegalArgumentException(
          "filename must not contain a path separator, was: " + value);
    }
    return value;
  }

  private static String headerValue(final String value, final String field) {
    Objects.requireNonNull(value, field + " must not be null");
    if (value.isBlank()) {
      throw new IllegalArgumentException(field + " must not be blank");
    }
    if (value.indexOf('\n') >= 0 || value.indexOf('\r') >= 0) {
      throw new IllegalArgumentException(
          field + " must not contain a line break: it would inject a MIME header");
    }
    return value;
  }
}
