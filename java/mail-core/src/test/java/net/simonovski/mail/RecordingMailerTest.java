package net.simonovski.mail;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class RecordingMailerTest {

  private static final String TEMPLATE_ID = "order-confirmation";
  private static final String LOCALE = "mk";
  private static final MailTemplate TEMPLATE =
      new MailTemplate("Order {{orderId}} confirmed", "Thanks {{name}}, your order is on the way.");

  private static TemplateRenderer renderer() {
    return new TemplateRenderer(Templates.singleton(TEMPLATE_ID, LOCALE, TEMPLATE));
  }

  private static Mail mailWith(final String recipient) {
    return new Mail(recipient, LOCALE, TEMPLATE_ID, Map.of("orderId", "123", "name", "Jane"), null);
  }

  @Test
  void nullRendererThrows() {
    assertThatThrownBy(() -> new RecordingMailer(null))
        .isInstanceOf(NullPointerException.class)
        .hasMessageContaining("renderer");
  }

  @Nested
  class Recording {

    @Test
    @DisplayName(
        "recorded mail carries the rendered subject and body, not just the template id — wording drift must be catchable")
    void recordsTheRequestAndTheRenderedText() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      final Mail mail = mailWith("jane@example.com");

      mailer.send(mail);

      final RecordedMail recorded = mailer.last().orElseThrow();
      assertThat(recorded.recipient()).isEqualTo("jane@example.com");
      assertThat(recorded.locale()).isEqualTo(LOCALE);
      assertThat(recorded.templateId()).isEqualTo(TEMPLATE_ID);
      assertThat(recorded.variables()).isEqualTo(mail.variables());
      assertThat(recorded.subject()).isEqualTo("Order 123 confirmed");
      assertThat(recorded.body()).isEqualTo("Thanks Jane, your order is on the way.");
    }

    @Test
    @DisplayName(
        "both bodies are recorded, so a suite can assert on the HTML a recipient would see")
    void recordsTheRenderedHtmlBodyToo() {
      final MailTemplate withHtml =
          new MailTemplate(
              "Order {{orderId}} confirmed",
              "Thanks {{name}}, your order is on the way.",
              "<p>Thanks {{name}}, your order is on the way.</p>");
      final RecordingMailer mailer =
          new RecordingMailer(
              new TemplateRenderer(Templates.singleton(TEMPLATE_ID, LOCALE, withHtml)));

      mailer.send(mailWith("jane@example.com"));

      final RecordedMail recorded = mailer.last().orElseThrow();
      assertThat(recorded.body()).isEqualTo("Thanks Jane, your order is on the way.");
      assertThat(recorded.htmlBody()).isEqualTo("<p>Thanks Jane, your order is on the way.</p>");
      assertThat(recorded.hasHtmlBody()).isTrue();
    }

    @Test
    void aTextOnlyTemplateRecordsNoHtmlBody() {
      final RecordingMailer mailer = new RecordingMailer(renderer());

      mailer.send(mailWith("jane@example.com"));

      assertThat(mailer.last().orElseThrow().htmlBody()).isNull();
      assertThat(mailer.last().orElseThrow().hasHtmlBody()).isFalse();
    }

    @Test
    @DisplayName("sent() is a snapshot — mail recorded after it was taken does not appear in it")
    void sentIsAnUnmodifiableSnapshot() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      mailer.send(mailWith("first@example.com"));

      final List<RecordedMail> snapshot = mailer.sent();
      assertThatThrownBy(() -> snapshot.add(mailer.last().orElseThrow()))
          .isInstanceOf(UnsupportedOperationException.class);

      mailer.send(mailWith("second@example.com"));

      assertThat(snapshot).hasSize(1);
      assertThat(mailer.sent()).hasSize(2);
    }

    @Test
    void recordsTheAttachmentsTheMailCarried() {
      final Attachment invoice =
          new Attachment(
              "invoice.pdf", "application/pdf", "bytes".getBytes(StandardCharsets.UTF_8));
      final RecordingMailer mailer = new RecordingMailer(renderer());

      mailer.send(mailWith("jane@example.com").withAttachments(List.of(invoice)));

      assertThat(mailer.last().orElseThrow().attachments()).containsExactly(invoice);
    }

    @Test
    void recordsAnEmptyAttachmentListForAMailWithNone() {
      final RecordingMailer mailer = new RecordingMailer(renderer());

      mailer.send(mailWith("jane@example.com"));

      assertThat(mailer.last().orElseThrow().attachments()).isEmpty();
    }

    @Test
    @DisplayName(
        "the sender is recorded, so a suite serving many organisations can assert which one sent")
    void recordsTheMailsOwnSender() {
      final Sender sender = Sender.of("org@example.com", "Org d.o.o.");
      final RecordingMailer mailer = new RecordingMailer(renderer());

      mailer.send(mailWith("jane@example.com").withSender(sender));

      assertThat(mailer.last().orElseThrow().sender()).isEqualTo(sender);
    }

    @Test
    void recordsNoSenderForAMailSendingAsTheTransportsFrom() {
      final RecordingMailer mailer = new RecordingMailer(renderer());

      mailer.send(mailWith("jane@example.com"));

      assertThat(mailer.last().orElseThrow().sender()).isNull();
    }

    @Test
    void aRenderingFailurePropagatesAndRecordsNothing() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      final Mail incomplete = new Mail("jane@example.com", LOCALE, TEMPLATE_ID, Map.of(), null);

      assertThatThrownBy(() -> mailer.send(incomplete))
          .isInstanceOf(TemplateRenderingException.class);

      assertThat(mailer.isEmpty()).isTrue();
    }
  }

  @Nested
  class Queries {

    @Test
    void toFiltersByRecipient() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      mailer.send(mailWith("jane@example.com"));
      mailer.send(mailWith("john@example.com"));
      mailer.send(mailWith("jane@example.com"));

      assertThat(mailer.to("jane@example.com")).hasSize(2);
      assertThat(mailer.to("john@example.com")).hasSize(1);
      assertThat(mailer.to("nobody@example.com")).isEmpty();
    }

    @Test
    void ofTemplateFiltersByTemplateId() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      mailer.send(mailWith("jane@example.com"));

      assertThat(mailer.ofTemplate(TEMPLATE_ID)).hasSize(1);
      assertThat(mailer.ofTemplate("some-other-template")).isEmpty();
    }

    @Test
    void lastReturnsTheMostRecentlySentMail() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      assertThat(mailer.last()).isEmpty();

      mailer.send(mailWith("jane@example.com"));
      mailer.send(mailWith("john@example.com"));

      assertThat(mailer.last()).isPresent();
      assertThat(mailer.last().orElseThrow().recipient()).isEqualTo("john@example.com");
    }

    @Test
    void lastToReturnsTheMostRecentMailToThatRecipient() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      assertThat(mailer.lastTo("jane@example.com")).isEmpty();

      mailer.send(mailWith("jane@example.com"));
      mailer.send(mailWith("john@example.com"));
      mailer.send(mailWith("jane@example.com"));

      assertThat(mailer.lastTo("john@example.com")).isPresent();
      assertThat(mailer.lastTo("jane@example.com")).isPresent();
      assertThat(mailer.count()).isEqualTo(3);
    }

    @Test
    void countAndIsEmptyReflectWhatWasRecorded() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      assertThat(mailer.isEmpty()).isTrue();
      assertThat(mailer.count()).isZero();

      mailer.send(mailWith("jane@example.com"));

      assertThat(mailer.isEmpty()).isFalse();
      assertThat(mailer.count()).isEqualTo(1);
    }

    @Test
    void clearEmptiesTheRecordedMail() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      mailer.send(mailWith("jane@example.com"));

      mailer.clear();

      assertThat(mailer.isEmpty()).isTrue();
      assertThat(mailer.count()).isZero();
    }
  }

  @Nested
  class Failure {

    @Test
    void failWithMakesSendThrowThatExactExceptionAndRecordsNothing() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      final MailTransportException failure = new MailTransportException("SMTP refused", 550);

      mailer.failWith(failure);

      assertThatThrownBy(() -> mailer.send(mailWith("jane@example.com"))).isSameAs(failure);
      assertThat(mailer.isEmpty()).isTrue();
    }

    @Test
    void stopFailingRestoresRecording() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      mailer.failWith(new MailTransportException("SMTP refused", 550));

      mailer.stopFailing();
      mailer.send(mailWith("jane@example.com"));

      assertThat(mailer.count()).isEqualTo(1);
    }

    @Test
    @DisplayName(
        "clear() does not undo failWith() — that is documented behaviour, not an oversight")
    void clearDoesNotClearTheConfiguredFailure() {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      final MailTransportException failure = new MailTransportException("SMTP refused", 550);
      mailer.failWith(failure);

      mailer.clear();

      assertThatThrownBy(() -> mailer.send(mailWith("jane@example.com"))).isSameAs(failure);
    }

    @Test
    void failWithNullThrows() {
      final RecordingMailer mailer = new RecordingMailer(renderer());

      assertThatThrownBy(() -> mailer.failWith(null))
          .isInstanceOf(NullPointerException.class)
          .hasMessageContaining("failure");
    }
  }

  @Nested
  class ThreadSafety {

    @Test
    @DisplayName("sends from many threads at once are all recorded — no mail lost to a race")
    void concurrentSendsAreAllRecorded() throws InterruptedException {
      final RecordingMailer mailer = new RecordingMailer(renderer());
      final int threadCount = 8;
      final int sendsPerThread = 50;
      final ExecutorService executor = Executors.newFixedThreadPool(threadCount);
      final CountDownLatch ready = new CountDownLatch(threadCount);
      final CountDownLatch start = new CountDownLatch(1);
      final AtomicInteger threadIndex = new AtomicInteger();

      try {
        for (int t = 0; t < threadCount; t++) {
          executor.submit(
              () -> {
                final int index = threadIndex.getAndIncrement();
                ready.countDown();
                awaitUninterruptibly(start);
                for (int i = 0; i < sendsPerThread; i++) {
                  mailer.send(mailWith("thread-" + index + "@example.com"));
                }
              });
        }
        ready.await();
        start.countDown();
        executor.shutdown();
        assertThat(executor.awaitTermination(30, TimeUnit.SECONDS)).isTrue();
      } finally {
        executor.shutdownNow();
      }

      assertThat(mailer.count()).isEqualTo(threadCount * sendsPerThread);
      assertThat(mailer.sent()).hasSize(threadCount * sendsPerThread);
    }

    private void awaitUninterruptibly(final CountDownLatch latch) {
      boolean interrupted = false;
      try {
        while (true) {
          try {
            latch.await();
            return;
          } catch (final InterruptedException e) {
            interrupted = true;
          }
        }
      } finally {
        if (interrupted) {
          Thread.currentThread().interrupt();
        }
      }
    }
  }
}
