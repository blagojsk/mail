package net.simonovski.mail;

import static com.github.tomakehurst.wiremock.client.WireMock.aResponse;
import static com.github.tomakehurst.wiremock.client.WireMock.post;
import static com.github.tomakehurst.wiremock.client.WireMock.urlPathEqualTo;
import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.github.tomakehurst.wiremock.core.WireMockConfiguration;
import com.github.tomakehurst.wiremock.junit5.WireMockExtension;
import java.net.URI;
import java.util.Map;
import java.util.Optional;
import net.simonovski.mail.brevo.BrevoApiMailer;
import net.simonovski.mail.brevo.BrevoConfig;
import net.simonovski.mail.internal.Json;
import net.simonovski.mail.resend.ResendApiMailer;
import net.simonovski.mail.resend.ResendConfig;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.RegisterExtension;

/** Behaviours the Go module has that the Java library gained to answer the same way. */
class ParityTest {

  @RegisterExtension
  private final WireMockExtension server =
      WireMockExtension.newInstance()
          .options(WireMockConfiguration.options().dynamicPort().bindAddress("127.0.0.1"))
          .build();

  private static final String SMILEY = "😀";

  @Test
  void aFilenameIsCountedInCodePointsNotUtf16Units() {
    final String atTheLimit = SMILEY.repeat(255) + "";
    assertThat(new Attachment(atTheLimit, "text/plain", new byte[] {1}).filename())
        .isEqualTo(atTheLimit);
    assertThatThrownBy(() -> new Attachment(SMILEY.repeat(256), "text/plain", new byte[] {1}))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("was: 256");
  }

  @Test
  void theBrevoApiKeyIsMaskedInToString() {
    final BrevoConfig config = BrevoConfig.of("secret-key", "from@example.com");
    assertThat(config.toString()).doesNotContain("secret-key").contains("apiKey=****");
    assertThat(config.apiKey()).isEqualTo("secret-key");
  }

  @Test
  void theResendApiKeyIsMaskedInToString() {
    final ResendConfig config = ResendConfig.of("secret-key", "from@example.com");
    assertThat(config.toString()).doesNotContain("secret-key").contains("apiKey=****");
    assertThat(config.apiKey()).isEqualTo("secret-key");
  }

  @Test
  void aBaseUriMustBeAbsolute() {
    assertThatThrownBy(() -> BrevoConfig.of("k", "a@b.c").withBaseUri(URI.create("/v3")))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("absolute");
    assertThatThrownBy(() -> ResendConfig.of("k", "a@b.c").withBaseUri(URI.create("api.resend")))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("absolute");
  }

  @Test
  void aLoneSurrogateBecomesTheReplacementCharacterInJson() {
    assertThat(Json.string("a\uD800b")).isEqualTo("\"a�b\"");
    assertThat(Json.string("a\uDC00")).isEqualTo("\"a�\"");
    assertThat(Json.string(SMILEY)).isEqualTo("\"" + SMILEY + "\"");
  }

  @Test
  void anErrorBodyIsTruncatedAtFiveHundredCodePointsWithoutSplittingOne() {
    server.stubFor(
        post(urlPathEqualTo("/v3/smtp/email"))
            .willReturn(aResponse().withStatus(500).withBody(SMILEY.repeat(600))));
    final BrevoApiMailer mailer =
        new BrevoApiMailer(
            BrevoConfig.of("k", "from@example.com")
                .withBaseUri(URI.create(server.baseUrl() + "/v3")),
            new TemplateRenderer((id, locale) -> Optional.of(new MailTemplate("Hi", "Body"))));

    assertThatThrownBy(() -> mailer.send(Mail.of("to@example.com", "en", "t", Map.of())))
        .isInstanceOfSatisfying(
            MailTransportException.class,
            e -> assertThat(e.getMessage()).isEqualTo("Brevo answered 500: " + SMILEY.repeat(500)));
  }

  @Test
  void resendTruncatesAnErrorBodyTheSameWay() {
    server.stubFor(
        post(urlPathEqualTo("/emails"))
            .willReturn(aResponse().withStatus(422).withBody(SMILEY.repeat(501))));
    final ResendApiMailer mailer =
        new ResendApiMailer(
            ResendConfig.of("k", "from@example.com").withBaseUri(URI.create(server.baseUrl())),
            new TemplateRenderer((id, locale) -> Optional.of(new MailTemplate("Hi", "Body"))));

    assertThatThrownBy(() -> mailer.send(Mail.of("to@example.com", "en", "t", Map.of())))
        .isInstanceOfSatisfying(
            MailTransportException.class,
            e ->
                assertThat(e.getMessage()).isEqualTo("Resend answered 422: " + SMILEY.repeat(500)));
  }
}
