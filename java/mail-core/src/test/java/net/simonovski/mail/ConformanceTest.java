package net.simonovski.mail;

import static com.github.tomakehurst.wiremock.client.WireMock.aResponse;
import static com.github.tomakehurst.wiremock.client.WireMock.post;
import static com.github.tomakehurst.wiremock.client.WireMock.urlPathEqualTo;
import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.github.tomakehurst.wiremock.core.WireMockConfiguration;
import com.github.tomakehurst.wiremock.junit5.WireMockExtension;
import java.io.InputStream;
import java.net.URI;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.stream.Stream;
import net.simonovski.mail.brevo.BrevoApiMailer;
import net.simonovski.mail.brevo.BrevoConfig;
import net.simonovski.mail.internal.Html;
import net.simonovski.mail.internal.Json;
import net.simonovski.mail.resend.ResendApiMailer;
import net.simonovski.mail.resend.ResendConfig;
import org.junit.jupiter.api.extension.RegisterExtension;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.MethodSource;

/** Answers the vectors of testdata/conformance.json, which the Go suite answers identically. */
class ConformanceTest {

  private static final JsonNode FIXTURE = load();

  @RegisterExtension
  private final WireMockExtension server =
      WireMockExtension.newInstance()
          .options(WireMockConfiguration.options().dynamicPort().bindAddress("127.0.0.1"))
          .build();

  private static JsonNode load() {
    try (InputStream in = ConformanceTest.class.getResourceAsStream("/conformance.json")) {
      return new ObjectMapper().readTree(in);
    } catch (final Exception e) {
      throw new IllegalStateException("reading the conformance fixture", e);
    }
  }

  static Stream<Arguments> cases(final String section) {
    final List<Arguments> out = new ArrayList<>();
    FIXTURE
        .get(section)
        .forEach(
            n -> out.add(Arguments.of(n.has("name") ? n.get("name").asText() : n.toString(), n)));
    return out.stream();
  }

  static Stream<Arguments> languageTags() {
    return cases("languageTags");
  }

  static Stream<Arguments> htmlEscape() {
    return cases("htmlEscape");
  }

  static Stream<Arguments> jsonString() {
    return cases("jsonString");
  }

  static Stream<Arguments> render() {
    return cases("render");
  }

  static Stream<Arguments> requiredVariables() {
    return cases("requiredVariables");
  }

  static Stream<Arguments> headers() {
    return cases("headers");
  }

  static Stream<Arguments> brevo() {
    return cases("brevo");
  }

  static Stream<Arguments> resend() {
    return cases("resend");
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("languageTags")
  void languageTags(final String label, final JsonNode c) {
    final String input = c.get("input").asText();
    if (c.get("expected").isNull()) {
      assertThatThrownBy(() -> Mail.of("recipient@example.com", input, "welcome", Map.of()))
          .isInstanceOf(IllegalArgumentException.class);
    } else {
      assertThat(Mail.of("recipient@example.com", input, "welcome", Map.of()).locale())
          .isEqualTo(c.get("expected").asText());
    }
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("htmlEscape")
  void htmlEscape(final String label, final JsonNode c) {
    assertThat(Html.escape(c.get("input").asText())).isEqualTo(c.get("expected").asText());
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("jsonString")
  void jsonString(final String label, final JsonNode c) {
    assertThat(Json.string(c.get("input").asText())).isEqualTo(c.get("expected").asText());
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("render")
  void render(final String label, final JsonNode c) {
    final MailTemplate template = template(c.get("template"));
    final TemplateRenderer renderer = new TemplateRenderer((id, locale) -> Optional.of(template));
    final Mail mail =
        Mail.of("recipient@example.com", "en", "template", variables(c.get("variables")));
    if (c.has("refusal")) {
      final JsonNode refusal = c.get("refusal");
      assertThat(refusal.get("type").asText()).isEqualTo("rendering");
      assertThatThrownBy(() -> renderer.render(mail))
          .isInstanceOfSatisfying(
              TemplateRenderingException.class,
              e ->
                  assertThat(e.variableName())
                      .isEqualTo(
                          refusal.get("variable").isNull()
                              ? Optional.empty()
                              : Optional.of(refusal.get("variable").asText())));
      return;
    }
    final RenderedMail rendered = renderer.render(mail);
    final JsonNode want = c.get("expected");
    assertThat(rendered.subject()).isEqualTo(want.get("subject").asText());
    assertThat(rendered.body()).isEqualTo(want.get("body").asText());
    assertThat(rendered.htmlBody())
        .isEqualTo(want.get("htmlBody").isNull() ? null : want.get("htmlBody").asText());
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("requiredVariables")
  void requiredVariables(final String label, final JsonNode c) {
    final List<String> want = new ArrayList<>();
    c.get("expected").forEach(n -> want.add(n.asText()));
    assertThat(TemplateRenderer.requiredVariables(template(c.get("template"))))
        .containsExactlyElementsOf(want);
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("headers")
  void headers(final String label, final JsonNode c) {
    final Map<String, String> headers = new LinkedHashMap<>();
    c.get("fields").forEach(f -> headers.put(f.get("name").asText(), f.get("value").asText()));
    final Mail mail = Mail.of("recipient@example.com", "en", "template", Map.of());
    if (c.get("refused").asBoolean()) {
      assertThatThrownBy(() -> mail.withHeaders(headers))
          .isInstanceOf(IllegalArgumentException.class);
    } else {
      assertThat(mail.withHeaders(headers).headers()).containsExactlyEntriesOf(headers);
    }
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("brevo")
  void brevo(final String name, final JsonNode c) {
    server.stubFor(post(urlPathEqualTo("/v3/smtp/email")).willReturn(aResponse().withStatus(201)));
    final JsonNode cfg = c.get("config");
    BrevoConfig config =
        BrevoConfig.of(cfg.get("apiKey").asText(), cfg.get("senderEmail").asText())
            .withBaseUri(URI.create(server.baseUrl() + "/v3"))
            .withTimeout(Duration.ofSeconds(5));
    config = config.withSenderName(text(cfg, "senderName")).withReplyTo(text(cfg, "replyTo"));
    final Mail mail = mail(c);
    new BrevoApiMailer(config, renderer(c, mail)).send(mail);
    assertThat(onlyBody()).isEqualTo(c.get("expectedBody").asText());
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("resend")
  void resend(final String name, final JsonNode c) {
    server.stubFor(post(urlPathEqualTo("/emails")).willReturn(aResponse().withStatus(200)));
    final JsonNode cfg = c.get("config");
    ResendConfig config =
        ResendConfig.of(cfg.get("apiKey").asText(), cfg.get("senderEmail").asText())
            .withBaseUri(URI.create(server.baseUrl()))
            .withTimeout(Duration.ofSeconds(5));
    config = config.withSenderName(text(cfg, "senderName")).withReplyTo(text(cfg, "replyTo"));
    final Mail mail = mail(c);
    new ResendApiMailer(config, renderer(c, mail)).send(mail);
    assertThat(onlyBody()).isEqualTo(c.get("expectedBody").asText());
  }

  private String onlyBody() {
    assertThat(server.getAllServeEvents()).hasSize(1);
    return server.getAllServeEvents().get(0).getRequest().getBodyAsString();
  }

  private static TemplateRenderer renderer(final JsonNode c, final Mail mail) {
    final MailTemplate template = template(c.get("template"));
    return new TemplateRenderer((id, locale) -> Optional.of(template));
  }

  private static Mail mail(final JsonNode c) {
    final JsonNode m = c.get("mail");
    Mail mail =
        Mail.of(
            m.get("recipient").asText(),
            m.get("locale").asText(),
            "case",
            variables(m.get("variables")));
    if (m.has("replyTo")) {
      mail = mail.withReplyTo(m.get("replyTo").asText());
    }
    if (m.has("sender")) {
      final JsonNode s = m.get("sender");
      mail = mail.withSender(Sender.of(s.get("email").asText(), text(s, "name")));
    }
    if (m.has("attachments")) {
      final List<Attachment> attachments = new ArrayList<>();
      m.get("attachments")
          .forEach(
              a ->
                  attachments.add(
                      new Attachment(
                          a.get("filename").asText(),
                          a.get("contentType").asText(),
                          Base64.getDecoder().decode(a.get("contentBase64").asText()))));
      mail = mail.withAttachments(attachments);
    }
    if (m.has("headers")) {
      final Map<String, String> headers = new LinkedHashMap<>();
      m.get("headers").forEach(h -> headers.put(h.get("name").asText(), h.get("value").asText()));
      mail = mail.withHeaders(headers);
    }
    return mail;
  }

  private static MailTemplate template(final JsonNode t) {
    return new MailTemplate(t.get("subject").asText(), t.get("body").asText(), text(t, "htmlBody"));
  }

  private static String text(final JsonNode n, final String field) {
    return n.has(field) && !n.get(field).isNull() ? n.get(field).asText() : null;
  }

  private static Map<String, String> variables(final JsonNode n) {
    final Map<String, String> out = new LinkedHashMap<>();
    if (n != null) {
      n.fields().forEachRemaining(e -> out.put(e.getKey(), e.getValue().asText()));
    }
    return out;
  }
}
