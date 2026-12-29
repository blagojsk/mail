package net.simonovski.mail.resend;

import static com.github.tomakehurst.wiremock.client.WireMock.aResponse;
import static com.github.tomakehurst.wiremock.client.WireMock.anyRequestedFor;
import static com.github.tomakehurst.wiremock.client.WireMock.post;
import static com.github.tomakehurst.wiremock.client.WireMock.urlEqualTo;
import static com.github.tomakehurst.wiremock.matching.UrlPattern.ANY;
import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.assertj.core.api.Assertions.catchThrowableOfType;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.github.tomakehurst.wiremock.core.WireMockConfiguration;
import com.github.tomakehurst.wiremock.junit5.WireMockExtension;
import com.github.tomakehurst.wiremock.verification.LoggedRequest;
import java.io.IOException;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import net.simonovski.mail.Attachment;
import net.simonovski.mail.Mail;
import net.simonovski.mail.MailTemplate;
import net.simonovski.mail.MailTransportException;
import net.simonovski.mail.Sender;
import net.simonovski.mail.TemplateNotFoundException;
import net.simonovski.mail.TemplateRenderer;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.RegisterExtension;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

/**
 * Asserts THE WIRE — the exact request Resend receives and the exact way each of its answers
 * becomes either nothing or a {@link MailTransportException} — rather than a round trip through a
 * stub that merely echoes what was sent.
 */
class ResendApiMailerTest {

  private static final String EMAILS_PATH = "/emails";

  @RegisterExtension
  private final WireMockExtension resend =
      WireMockExtension.newInstance()
          .options(WireMockConfiguration.options().dynamicPort().bindAddress("127.0.0.1"))
          .build();

  private final ObjectMapper mapper = new ObjectMapper();

  @Test
  void plainSendPostsTheDocumentedBody() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    final LoggedRequest request = onlyRequest();
    assertThat(request.getUrl()).isEqualTo(EMAILS_PATH);
    assertThat(request.getHeader("authorization")).isEqualTo("Bearer test-api-key");
    assertThat(request.getHeader("content-type")).isEqualTo("application/json");
    assertThat(request.getHeader("accept")).isEqualTo("application/json");
    assertThat(request.getBodyAsString())
        .isEqualTo(
            "{\"from\":\"sender@example.com\","
                + "\"to\":[\"to@example.com\"],"
                + "\"subject\":\"Hi\","
                + "\"text\":\"Body text\"}");
  }

  @Test
  void aConfigSenderNameAppearsInTheFromField() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config().withSenderName("Acme Team"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"from\":\"Acme Team <sender@example.com>\","
                + "\"to\":[\"to@example.com\"],"
                + "\"subject\":\"Hi\","
                + "\"text\":\"Body text\"}");
  }

  @Test
  @DisplayName("a mail's own sender replaces the configured sender and name entirely")
  void aMailsOwnSenderOverridesTheConfigured() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config().withSenderName("Acme Team"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of())
            .withSender(Sender.of("org@example.com", "Org d.o.o.")));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"from\":\"Org d.o.o. <org@example.com>\","
                + "\"to\":[\"to@example.com\"],"
                + "\"subject\":\"Hi\","
                + "\"text\":\"Body text\"}");
  }

  @Test
  void aSenderWithoutANameSendsTheBareAddress() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config().withSenderName("Acme Team"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of())
            .withSender(Sender.of("org@example.com")));

    assertThat(onlyRequest().getBodyAsString()).startsWith("{\"from\":\"org@example.com\",");
  }

  @Test
  @DisplayName(
      "a display name carrying an RFC 5322 special is quoted, its own quotes escaped first")
  void aDisplayNameNeedingQuotingIsWrappedAndEscaped() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of())
            .withSender(Sender.of("org@example.com", "Org, d.o.o.")));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"from\":\"\\\"Org, d.o.o.\\\" <org@example.com>\","
                + "\"to\":[\"to@example.com\"],"
                + "\"subject\":\"Hi\","
                + "\"text\":\"Body text\"}");
  }

  @Test
  void aConfigLevelReplyToIsSentWhenTheMailHasNone() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config().withReplyTo("support@example.com"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"from\":\"sender@example.com\","
                + "\"to\":[\"to@example.com\"],"
                + "\"reply_to\":\"support@example.com\","
                + "\"subject\":\"Hi\","
                + "\"text\":\"Body text\"}");
  }

  @Test
  void theMailsOwnReplyToOverridesTheConfigs() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config().withReplyTo("support@example.com"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of()).withReplyTo("personal@example.com"));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"from\":\"sender@example.com\","
                + "\"to\":[\"to@example.com\"],"
                + "\"reply_to\":\"personal@example.com\","
                + "\"subject\":\"Hi\","
                + "\"text\":\"Body text\"}");
  }

  @Test
  @DisplayName("a template with an HTML body sends html beside text")
  void anHtmlBodyIsSentAsHtml() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(),
            rendererFor(
                "welcome", "en", new MailTemplate("Hi", "Body text", "<p>Body {{who}}</p>")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of("who", "<b>you</b>")));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"from\":\"sender@example.com\","
                + "\"to\":[\"to@example.com\"],"
                + "\"subject\":\"Hi\","
                + "\"text\":\"Body text\","
                + "\"html\":\"<p>Body &lt;b&gt;you&lt;/b&gt;</p>\"}");
  }

  @Test
  @DisplayName("no HTML body means no html key at all — an empty one would be a blank mail")
  void aTextOnlyTemplateSendsNoHtmlKey() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    assertThat(onlyRequest().getBodyAsString()).doesNotContain("\"html\"");
  }

  @Test
  @DisplayName(
      "an attachment is Resend's `attachments` array: a filename and base64 content, no media type")
  void anAttachmentIsSentAsFilenameAndBase64Content() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final byte[] pdf = "%PDF-1.7 body".getBytes(StandardCharsets.UTF_8);
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of())
            .withAttachments(List.of(new Attachment("invoice.pdf", "application/pdf", pdf))));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"from\":\"sender@example.com\","
                + "\"to\":[\"to@example.com\"],"
                + "\"subject\":\"Hi\","
                + "\"text\":\"Body text\","
                + "\"attachments\":[{\"filename\":\"invoice.pdf\",\"content\":\""
                + Base64.getEncoder().encodeToString(pdf)
                + "\"}]}");
  }

  @Test
  void twoAttachmentsAreSentInOrderAsOneArray() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of())
            .withAttachments(
                List.of(
                    new Attachment("one.pdf", "application/pdf", new byte[] {1}),
                    new Attachment("two.csv", "text/csv", new byte[] {2}))));

    final JsonNode attachments =
        mapper.readTree(onlyRequest().getBodyAsString()).get("attachments");
    assertThat(attachments).hasSize(2);
    assertThat(attachments.get(0).get("filename").asText()).isEqualTo("one.pdf");
    assertThat(attachments.get(1).get("filename").asText()).isEqualTo("two.csv");
    assertThat(Base64.getDecoder().decode(attachments.get(0).get("content").asText()))
        .containsExactly(1);
    assertThat(Base64.getDecoder().decode(attachments.get(1).get("content").asText()))
        .containsExactly(2);
  }

  @Test
  @DisplayName("no attachments means no `attachments` key")
  void aMailWithoutAttachmentsSendsNoAttachmentsKey() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    assertThat(onlyRequest().getBodyAsString()).doesNotContain("attachments");
  }

  @Test
  void cyrillicAndAQuoteSurviveEscapingAndUtf8() throws Exception {
    stubStatus(200, "{\"id\":\"abc\"}");
    // Reads "Zdravo, "Acme"!" -- Cyrillic plus an embedded double quote in one value, proving
    // both RFC 8259 escaping and that the body reaches the wire as UTF-8, not Latin-1 or ASCII.
    final String cyrillicWithQuote = "Здраво, \"Акме\"!";
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "{{greeting}}")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of("greeting", cyrillicWithQuote)));

    final JsonNode body = mapper.readTree(onlyRequest().getBodyAsString());
    assertThat(body.get("text").asText()).isEqualTo(cyrillicWithQuote);
  }

  @ParameterizedTest
  @ValueSource(ints = {400, 401, 422, 429, 500})
  void aNonSuccessStatusBecomesATransportExceptionCarryingIt(final int status) {
    final String errorBody = "{\"name\":\"validation_error\",\"message\":\"Resend said no\"}";
    stubStatus(status, errorBody);
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    final MailTransportException exception =
        catchThrowableOfType(
            MailTransportException.class,
            () -> mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of())));

    assertThat(exception.statusCode()).hasValue(status);
    assertThat(exception.getMessage()).contains(String.valueOf(status)).contains(errorBody);
  }

  @Test
  void anOverLongErrorBodyIsTruncatedToFiveHundredCharacters() {
    final String longBody = "x".repeat(600);
    stubStatus(400, longBody);
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    assertThatThrownBy(() -> mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of())))
        .isInstanceOf(MailTransportException.class)
        .hasMessage("Resend answered 400: " + "x".repeat(500));
  }

  @Test
  void aConnectionFailureBecomesATransportExceptionWithACause() throws Exception {
    final int deadPort;
    try (ServerSocket socket = new ServerSocket(0, 1, InetAddress.getLoopbackAddress())) {
      deadPort = socket.getLocalPort();
    }
    final ResendConfig config =
        ResendConfig.of("test-api-key", "sender@example.com")
            .withBaseUri(URI.create("http://localhost:" + deadPort))
            .withTimeout(Duration.ofMillis(500));
    final ResendApiMailer mailer =
        new ResendApiMailer(
            config, rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    assertThatThrownBy(() -> mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of())))
        .isInstanceOf(MailTransportException.class)
        .hasCauseInstanceOf(IOException.class);
  }

  @Test
  void aTemplateFailureNeverReachesTheNetwork() {
    final TemplateRenderer renderer = new TemplateRenderer((id, locale) -> Optional.empty());
    final ResendApiMailer mailer = new ResendApiMailer(config(), renderer);

    assertThatThrownBy(() -> mailer.send(Mail.of("to@example.com", "en", "missing", Map.of())))
        .isInstanceOf(TemplateNotFoundException.class);

    assertThat(resend.findAll(anyRequestedFor(ANY))).isEmpty();
  }

  private ResendConfig config() {
    return ResendConfig.of("test-api-key", "sender@example.com")
        .withBaseUri(URI.create(resend.baseUrl()))
        .withTimeout(Duration.ofSeconds(5));
  }

  private TemplateRenderer rendererFor(
      final String templateId, final String locale, final MailTemplate template) {
    return new TemplateRenderer(
        (id, loc) ->
            id.equals(templateId) && loc.equals(locale) ? Optional.of(template) : Optional.empty());
  }

  private void stubStatus(final int status, final String body) {
    resend.stubFor(
        post(urlEqualTo(EMAILS_PATH))
            .willReturn(
                aResponse()
                    .withStatus(status)
                    .withHeader("Content-Type", "application/json")
                    .withBody(body)));
  }

  private LoggedRequest onlyRequest() {
    final List<LoggedRequest> requests = resend.findAll(anyRequestedFor(ANY));
    assertThat(requests).hasSize(1);
    return requests.get(0);
  }
}
