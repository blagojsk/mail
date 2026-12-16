package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.nio.charset.StandardCharsets;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class AttachmentTest {

  private static final byte[] CONTENT = "%PDF-1.7 bytes".getBytes(StandardCharsets.UTF_8);

  private static Attachment attachment(final String filename) {
    return new Attachment(filename, "application/pdf", CONTENT);
  }

  @Nested
  class Filename {

    @Test
    void nullIsRejected() {
      assertThatThrownBy(() -> attachment(null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("filename");
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "   "})
    void blankIsRejected(final String filename) {
      assertThatThrownBy(() -> attachment(filename))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessageContaining("filename");
    }

    @ParameterizedTest
    @DisplayName("a line break would end the MIME header carrying the filename, so it is refused")
    @ValueSource(strings = {"in\nvoice.pdf", "in\rvoice.pdf", "invoice.pdf\r\nX-Evil: yes"})
    void lineBreaksAreRejected(final String filename) {
      assertThatThrownBy(() -> attachment(filename))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessageContaining("line break");
    }

    @ParameterizedTest
    @ValueSource(strings = {"../../etc/passwd", "dir/invoice.pdf", "dir\\invoice.pdf"})
    void pathSeparatorsAreRejected(final String filename) {
      assertThatThrownBy(() -> attachment(filename))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessageContaining("path separator");
    }

    @Test
    void overTwoHundredAndFiftyFiveCharactersIsRejected() {
      assertThatThrownBy(() -> attachment("x".repeat(256)))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessageContaining("255");
    }

    @Test
    void exactlyTwoHundredAndFiftyFiveCharactersIsAccepted() {
      assertThat(attachment("x".repeat(255)).filename()).hasSize(255);
    }

    @Test
    void aNonAsciiFilenameIsAccepted() {
      assertThat(attachment("фактура.pdf").filename()).isEqualTo("фактура.pdf");
    }
  }

  @Nested
  class ContentType {

    @Test
    void nullIsRejected() {
      assertThatThrownBy(() -> new Attachment("invoice.pdf", null, CONTENT))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("contentType");
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "   "})
    void blankIsRejected(final String contentType) {
      assertThatThrownBy(() -> new Attachment("invoice.pdf", contentType, CONTENT))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessageContaining("contentType");
    }

    @ParameterizedTest
    @ValueSource(strings = {"application/\npdf", "application/pdf\r"})
    void lineBreaksAreRejected(final String contentType) {
      assertThatThrownBy(() -> new Attachment("invoice.pdf", contentType, CONTENT))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessageContaining("line break");
    }

    @Test
    void aParameterisedTypeIsAccepted() {
      assertThat(new Attachment("data.csv", "text/csv; charset=UTF-8", CONTENT).contentType())
          .isEqualTo("text/csv; charset=UTF-8");
    }
  }

  @Nested
  class Content {

    @Test
    void nullIsRejected() {
      assertThatThrownBy(() -> new Attachment("invoice.pdf", "application/pdf", null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("content");
    }

    @Test
    @DisplayName("an empty attachment is a bug rather than a file, and is refused")
    void emptyIsRejected() {
      assertThatThrownBy(() -> new Attachment("invoice.pdf", "application/pdf", new byte[0]))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessageContaining("empty");
    }

    @Test
    @DisplayName("the array is copied in, so mutating the caller's copy afterwards changes nothing")
    void contentIsCopiedOnTheWayIn() {
      final byte[] source = {1, 2, 3};
      final Attachment attachment = new Attachment("f.bin", "application/octet-stream", source);

      source[0] = 99;

      assertThat(attachment.content()).containsExactly(1, 2, 3);
    }

    @Test
    @DisplayName("the array is copied out, so a caller cannot reach in and change what is sent")
    void contentIsCopiedOnTheWayOut() {
      final Attachment attachment =
          new Attachment("f.bin", "application/octet-stream", new byte[] {1, 2, 3});

      attachment.content()[0] = 99;

      assertThat(attachment.content()).containsExactly(1, 2, 3);
    }

    @Test
    void sizeIsTheByteCount() {
      assertThat(attachment("invoice.pdf").size()).isEqualTo(CONTENT.length);
    }
  }

  @Nested
  class ValueSemantics {

    @Test
    @DisplayName(
        "two attachments carrying the same bytes are equal — the record default would compare arrays by identity")
    void equalityComparesTheBytes() {
      final Attachment one = new Attachment("f.bin", "application/pdf", new byte[] {1, 2});
      final Attachment same = new Attachment("f.bin", "application/pdf", new byte[] {1, 2});
      final Attachment otherBytes = new Attachment("f.bin", "application/pdf", new byte[] {1, 3});
      final Attachment otherName = new Attachment("g.bin", "application/pdf", new byte[] {1, 2});
      final Attachment otherType = new Attachment("f.bin", "text/plain", new byte[] {1, 2});

      assertThat(one).isEqualTo(same).hasSameHashCodeAs(same);
      assertThat(one).isNotEqualTo(otherBytes).isNotEqualTo(otherName).isNotEqualTo(otherType);
      assertThat(one).isNotEqualTo("not an attachment").isNotEqualTo(null);
      assertThat(one).isEqualTo(one);
    }

    @Test
    @DisplayName(
        "toString reports the size and never the bytes — an attachment is often a document about a person")
    void toStringCarriesNoContent() {
      final Attachment attachment =
          new Attachment(
              "invoice.pdf", "application/pdf", "SECRET".getBytes(StandardCharsets.UTF_8));

      assertThat(attachment.toString())
          .contains("invoice.pdf")
          .contains("application/pdf")
          .contains("6 bytes")
          .doesNotContain("SECRET");
    }
  }
}
