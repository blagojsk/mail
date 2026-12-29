package net.simonovski.mail.brevo;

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
 * Asserts THE WIRE — the exact request Brevo receives and the exact way each of its answers becomes
 * either nothing or a {@link MailTransportException} — rather than a round trip through a stub that
 * merely echoes what was sent.
 */
class BrevoApiMailerTest {

  private static final String SMTP_EMAIL_PATH = "/v3/smtp/email";

  @RegisterExtension
  private final WireMockExtension brevo =
      WireMockExtension.newInstance()
          .options(WireMockConfiguration.options().dynamicPort().bindAddress("127.0.0.1"))
          .build();

  private final ObjectMapper mapper = new ObjectMapper();

  @Test
  void plainSendPostsTheDocumentedBody() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    final LoggedRequest request = onlyRequest();
    assertThat(request.getUrl()).isEqualTo(SMTP_EMAIL_PATH);
    assertThat(request.getHeader("api-key")).isEqualTo("test-api-key");
    assertThat(request.getHeader("content-type")).isEqualTo("application/json");
    assertThat(request.getHeader("accept")).isEqualTo("application/json");
    assertThat(request.getBodyAsString())
        .isEqualTo(
            "{\"sender\":{\"email\":\"sender@example.com\"},"
                + "\"to\":[{\"email\":\"to@example.com\"}],"
                + "\"subject\":\"Hi\","
                + "\"textContent\":\"Body text\"}");
  }

  @Test
  void aSenderNameAppearsInTheSenderObject() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config().withSenderName("Acme Team"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"sender\":{\"email\":\"sender@example.com\",\"name\":\"Acme Team\"},"
                + "\"to\":[{\"email\":\"to@example.com\"}],"
                + "\"subject\":\"Hi\","
                + "\"textContent\":\"Body text\"}");
  }

  @Test
  @DisplayName("a mail's own sender replaces the configured sender object entirely, name included")
  void aMailsOwnSenderOverridesTheConfigured() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config().withSenderName("Acme Team"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of())
            .withSender(Sender.of("org@example.com", "Org d.o.o.")));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"sender\":{\"email\":\"org@example.com\",\"name\":\"Org d.o.o.\"},"
                + "\"to\":[{\"email\":\"to@example.com\"}],"
                + "\"subject\":\"Hi\","
                + "\"textContent\":\"Body text\"}");
  }

  @Test
  void aSenderWithoutANameSendsTheAddressAlone() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config().withSenderName("Acme Team"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of())
            .withSender(Sender.of("org@example.com")));

    assertThat(onlyRequest().getBodyAsString())
        .startsWith("{\"sender\":{\"email\":\"org@example.com\"},");
  }

  @Test
  void aConfigLevelReplyToIsSentWhenTheMailHasNone() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config().withReplyTo("support@example.com"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"sender\":{\"email\":\"sender@example.com\"},"
                + "\"to\":[{\"email\":\"to@example.com\"}],"
                + "\"replyTo\":{\"email\":\"support@example.com\"},"
                + "\"subject\":\"Hi\","
                + "\"textContent\":\"Body text\"}");
  }

  @Test
  void theMailsOwnReplyToOverridesTheConfigs() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config().withReplyTo("support@example.com"),
            rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of()).withReplyTo("personal@example.com"));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"sender\":{\"email\":\"sender@example.com\"},"
                + "\"to\":[{\"email\":\"to@example.com\"}],"
                + "\"replyTo\":{\"email\":\"personal@example.com\"},"
                + "\"subject\":\"Hi\","
                + "\"textContent\":\"Body text\"}");
  }

  @Test
  @DisplayName("a template with an HTML body sends htmlContent beside textContent")
  void anHtmlBodyIsSentAsHtmlContent() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config(),
            rendererFor(
                "welcome", "en", new MailTemplate("Hi", "Body text", "<p>Body {{who}}</p>")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of("who", "<b>you</b>")));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"sender\":{\"email\":\"sender@example.com\"},"
                + "\"to\":[{\"email\":\"to@example.com\"}],"
                + "\"subject\":\"Hi\","
                + "\"textContent\":\"Body text\","
                + "\"htmlContent\":\"<p>Body &lt;b&gt;you&lt;/b&gt;</p>\"}");
  }

  @Test
  @DisplayName("no HTML body means no htmlContent key at all — an empty one would be a blank mail")
  void aTextOnlyTemplateSendsNoHtmlContentKey() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    assertThat(onlyRequest().getBodyAsString()).doesNotContain("htmlContent");
  }

  @Test
  @DisplayName(
      "an attachment is Brevo's `attachment` array: a name and base64 content, no media type")
  void anAttachmentIsSentAsNameAndBase64Content() throws Exception {
    stubStatus(201, "{}");
    final byte[] pdf = "%PDF-1.7 body".getBytes(StandardCharsets.UTF_8);
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of())
            .withAttachments(List.of(new Attachment("invoice.pdf", "application/pdf", pdf))));

    assertThat(onlyRequest().getBodyAsString())
        .isEqualTo(
            "{\"sender\":{\"email\":\"sender@example.com\"},"
                + "\"to\":[{\"email\":\"to@example.com\"}],"
                + "\"subject\":\"Hi\","
                + "\"textContent\":\"Body text\","
                + "\"attachment\":[{\"name\":\"invoice.pdf\",\"content\":\""
                + Base64.getEncoder().encodeToString(pdf)
                + "\"}]}");
  }

  @Test
  void twoAttachmentsAreSentInOrderAsOneArray() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(
        Mail.of("to@example.com", "en", "welcome", Map.of())
            .withAttachments(
                List.of(
                    new Attachment("one.pdf", "application/pdf", new byte[] {1}),
                    new Attachment("two.csv", "text/csv", new byte[] {2}))));

    final JsonNode attachments = mapper.readTree(onlyRequest().getBodyAsString()).get("attachment");
    assertThat(attachments).hasSize(2);
    assertThat(attachments.get(0).get("name").asText()).isEqualTo("one.pdf");
    assertThat(attachments.get(1).get("name").asText()).isEqualTo("two.csv");
    assertThat(Base64.getDecoder().decode(attachments.get(1).get("content").asText()))
        .containsExactly(2);
  }

  @Test
  @DisplayName("no attachments means no `attachment` key")
  void aMailWithoutAttachmentsSendsNoAttachmentKey() throws Exception {
    stubStatus(201, "{}");
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of()));

    assertThat(onlyRequest().getBodyAsString()).doesNotContain("attachment");
  }

  @Test
  void cyrillicAndAQuoteSurviveEscapingAndUtf8() throws Exception {
    stubStatus(201, "{}");
    // Reads "Zdravo, "Acme"!" -- Cyrillic plus an embedded double quote in one value, proving
    // both RFC 8259 escaping and that the body reaches the wire as UTF-8, not Latin-1 or ASCII.
    final String cyrillicWithQuote = "Здраво, \"Акме\"!";
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "{{greeting}}")));

    mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of("greeting", cyrillicWithQuote)));

    final JsonNode body = mapper.readTree(onlyRequest().getBodyAsString());
    assertThat(body.get("textContent").asText()).isEqualTo(cyrillicWithQuote);
  }

  @ParameterizedTest
  @ValueSource(ints = {400, 401, 429, 500})
  void aNonSuccessStatusBecomesATransportExceptionCarryingIt(final int status) {
    final String errorBody = "{\"code\":\"failure\",\"message\":\"Brevo said no\"}";
    stubStatus(status, errorBody);
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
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
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config(), rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    assertThatThrownBy(() -> mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of())))
        .isInstanceOf(MailTransportException.class)
        .hasMessage("Brevo answered 400: " + "x".repeat(500));
  }

  @Test
  void aConnectionFailureBecomesATransportExceptionWithACause() throws Exception {
    final int deadPort;
    try (ServerSocket socket = new ServerSocket(0, 1, InetAddress.getLoopbackAddress())) {
      deadPort = socket.getLocalPort();
    }
    final BrevoConfig config =
        BrevoConfig.of("test-api-key", "sender@example.com")
            .withBaseUri(URI.create("http://localhost:" + deadPort + "/v3"))
            .withTimeout(Duration.ofMillis(500));
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            config, rendererFor("welcome", "en", new MailTemplate("Hi", "Body text")));

    assertThatThrownBy(() -> mailer.send(Mail.of("to@example.com", "en", "welcome", Map.of())))
        .isInstanceOf(MailTransportException.class)
        .hasCauseInstanceOf(IOException.class);
  }

  @Test
  void aTemplateFailureNeverReachesTheNetwork() {
    final TemplateRenderer renderer = new TemplateRenderer((id, locale) -> Optional.empty());
    final BrevoApiMailer mailer = new BrevoApiMailer(config(), renderer);

    assertThatThrownBy(() -> mailer.send(Mail.of("to@example.com", "en", "missing", Map.of())))
        .isInstanceOf(TemplateNotFoundException.class);

    assertThat(brevo.findAll(anyRequestedFor(ANY))).isEmpty();
  }

  private BrevoConfig config() {
    return BrevoConfig.of("test-api-key", "sender@example.com")
        .withBaseUri(URI.create(brevo.baseUrl() + "/v3"))
        .withTimeout(Duration.ofSeconds(5));
  }

  private TemplateRenderer rendererFor(
      final String templateId, final String locale, final MailTemplate template) {
    return new TemplateRenderer(
        (id, loc) ->
            id.equals(templateId) && loc.equals(locale) ? Optional.of(template) : Optional.empty());
  }

  private void stubStatus(final int status, final String body) {
    brevo.stubFor(
        post(urlEqualTo(SMTP_EMAIL_PATH))
            .willReturn(
                aResponse()
                    .withStatus(status)
                    .withHeader("Content-Type", "application/json")
                    .withBody(body)));
  }

  private LoggedRequest onlyRequest() {
    final List<LoggedRequest> requests = brevo.findAll(anyRequestedFor(ANY));
    assertThat(requests).hasSize(1);
    return requests.get(0);
  }
}
