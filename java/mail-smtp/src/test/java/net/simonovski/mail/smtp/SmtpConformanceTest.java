package net.simonovski.mail.smtp;

import static org.assertj.core.api.Assertions.assertThat;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.InputStream;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Stream;
import net.simonovski.mail.Attachment;
import net.simonovski.mail.Mail;
import net.simonovski.mail.MailTemplate;
import net.simonovski.mail.Sender;
import net.simonovski.mail.TemplateRenderer;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.MethodSource;

/**
 * Sends every "smtp" case of testdata/conformance.json and requires the DATA the server receives to
 * equal the lines the Go suite requires. Only three things are normalised, as in the Go suite: the
 * random part of the Message-ID, the value of Date, and each multipart boundary (BOUNDARY-1,
 * BOUNDARY-2, in order of first appearance).
 */
class SmtpConformanceTest {

  private static final Pattern MESSAGE_ID = Pattern.compile("^Message-ID: <[0-9a-f]{32}@");
  private static final Pattern BOUNDARY = Pattern.compile("[0-9a-f]{60}");

  static Stream<Arguments> cases() throws Exception {
    try (InputStream in = SmtpConformanceTest.class.getResourceAsStream("/conformance.json")) {
      final List<Arguments> out = new ArrayList<>();
      new ObjectMapper()
          .readTree(in)
          .get("smtp")
          .forEach(c -> out.add(Arguments.of(c.get("name").asText(), c)));
      return out.stream();
    }
  }

  static List<String> normalise(final String data) {
    final Map<String, String> names = new LinkedHashMap<>();
    final List<String> out = new ArrayList<>();
    for (String line : data.split("\r\n", -1)) {
      final Matcher id = MESSAGE_ID.matcher(line);
      if (id.find()) {
        line = id.replaceFirst("Message-ID: <MESSAGE-ID@");
      } else if (line.startsWith("Date: ")) {
        line = "Date: DATE";
      }
      final Matcher boundary = BOUNDARY.matcher(line);
      final StringBuilder replaced = new StringBuilder();
      while (boundary.find()) {
        final String token = boundary.group();
        names.putIfAbsent(token, "BOUNDARY-" + (names.size() + 1));
        boundary.appendReplacement(replaced, names.get(token));
      }
      boundary.appendTail(replaced);
      out.add(replaced.toString());
    }
    return out;
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("cases")
  void theDataIsTheDataGoWrites(final String name, final JsonNode c) throws Exception {
    try (TestSmtpServer server = TestSmtpServer.server().start()) {
      SmtpConfig config =
          SmtpConfig.of("127.0.0.1", server.port(), c.get("config").get("from").asText())
              .withStartTls(false);
      if (c.get("config").has("replyTo")) {
        config = config.withReplyTo(c.get("config").get("replyTo").asText());
      }
      final JsonNode m = c.get("mail");
      final JsonNode t = c.get("template");
      final MailTemplate template =
          new MailTemplate(
              t.get("subject").asText(),
              t.get("body").asText(),
              t.has("htmlBody") ? t.get("htmlBody").asText() : null);
      final Map<String, String> variables = new LinkedHashMap<>();
      m.get("variables")
          .fields()
          .forEachRemaining(e -> variables.put(e.getKey(), e.getValue().asText()));
      Mail mail = Mail.of(m.get("recipient").asText(), m.get("locale").asText(), "case", variables);
      if (m.has("replyTo")) {
        mail = mail.withReplyTo(m.get("replyTo").asText());
      }
      if (m.has("sender")) {
        final JsonNode s = m.get("sender");
        mail =
            mail.withSender(
                Sender.of(s.get("email").asText(), s.has("name") ? s.get("name").asText() : null));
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

      new SmtpMailer(config, new TemplateRenderer((id, locale) -> Optional.of(template)))
          .send(mail);

      final List<String> want = new ArrayList<>();
      c.get("expectedData").forEach(l -> want.add(l.asText()));
      assertThat(normalise(server.onlyDelivery().dataText())).containsExactlyElementsOf(want);
    }
  }
}
