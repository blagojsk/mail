package net.simonovski.mail.resend;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import java.util.Map;
import java.util.Objects;
import net.simonovski.mail.Attachment;
import net.simonovski.mail.Mail;
import net.simonovski.mail.MailTransportException;
import net.simonovski.mail.Mailer;
import net.simonovski.mail.RenderedMail;
import net.simonovski.mail.Sender;
import net.simonovski.mail.TemplateRenderer;
import net.simonovski.mail.internal.Json;

/**
 * A {@link Mailer} that posts to Resend's {@code /emails} endpoint over {@link HttpClient}.
 *
 * <h2>What this deliberately does not do, yet</h2>
 *
 * <ul>
 *   <li><strong>No Resend-side templates</strong> ({@code template} on their API). Template
 *       ownership stays with the consumer's {@link net.simonovski.mail.TemplateCatalog} — routing
 *       wording through Resend's own template store instead would split a message's text across two
 *       systems that version independently, and would make one consumer's mail untestable in the
 *       other's suite, since {@link net.simonovski.mail.RecordingMailer} has no way to render a
 *       template it does not hold.
 *   <li><strong>No webhooks.</strong> Delivery and bounce callbacks, and therefore any
 *       deliverability reporting built on them, are a later wave.
 *   <li><strong>No audiences or broadcasts.</strong> Resend's marketing API is out of scope; this
 *       class speaks to one endpoint for one purpose: sending a message this library already
 *       rendered.
 * </ul>
 *
 * <h2>Sender and Reply-To precedence</h2>
 *
 * <p>A {@link Mail}'s own {@code replyTo} wins over {@link ResendConfig#replyTo()} when both are
 * present — the per-message address is the more specific statement, and a caller who set one meant
 * it. The config's value is what applies when a message sets none. A {@link Sender} works the same
 * way against {@link ResendConfig#senderEmail()} and {@link ResendConfig#senderName()}, and takes
 * both fields together: a message sending as another identity does not keep the configured display
 * name.
 *
 * <p>Thread-safe: build one and share it, per {@link Mailer}'s contract.
 */
public final class ResendApiMailer implements Mailer {

  private static final String EMAILS_PATH = "/emails";

  // Long enough to show the useful part of a Resend error payload (their errors are short JSON
  // objects), short enough that a misbehaving stub or proxy returning something enormous cannot
  // turn a refusal message into a memory problem.
  private static final int MAX_ERROR_BODY_LENGTH = 500;

  // RFC 5322 specials inside a name-addr's display-name: left unquoted they change what the header
  // means (a comma would split the name into two addresses, a "<" would be read as starting the
  // angle-addr early), so a name containing any of them — the double quote included, since it would
  // otherwise end the quoted-string before the name does — must be wrapped in one.
  private static final String NAME_ADDR_SPECIALS = "()<>[]:;@\\,\"";

  private final ResendConfig config;
  private final TemplateRenderer renderer;
  private final HttpClient httpClient;
  private final URI endpoint;

  /** Builds its own {@link HttpClient}, with a connect timeout of {@code config.timeout()}. */
  public ResendApiMailer(final ResendConfig config, final TemplateRenderer renderer) {
    this(
        config,
        renderer,
        HttpClient.newBuilder()
            .connectTimeout(Objects.requireNonNull(config, "config must not be null").timeout())
            .build());
  }

  /**
   * For a consumer that manages its own {@link HttpClient} — a shared connection pool, a
   * virtual-thread executor, an outbound proxy configured on the client rather than here.
   */
  public ResendApiMailer(
      final ResendConfig config, final TemplateRenderer renderer, final HttpClient httpClient) {
    this.config = Objects.requireNonNull(config, "config must not be null");
    this.renderer = Objects.requireNonNull(renderer, "renderer must not be null");
    this.httpClient = Objects.requireNonNull(httpClient, "httpClient must not be null");
    this.endpoint = URI.create(config.baseUri().toString() + EMAILS_PATH);
  }

  /**
   * @throws net.simonovski.mail.TemplateNotFoundException if the catalogue has no template for this
   *     id and locale
   * @throws net.simonovski.mail.TemplateRenderingException if a placeholder has no variable, or the
   *     rendered subject is not a legal header value
   * @throws MailTransportException if Resend refused the request or could not be reached
   */
  @Override
  public void send(final Mail mail) {
    // Rendered before anything touches the network: a template bug must never surface as an HTTP
    // failure, and this is what guarantees WireMock (or Resend) sees zero requests for a mail that
    // never had valid text to send.
    final RenderedMail rendered = renderer.render(mail);
    final HttpRequest request =
        HttpRequest.newBuilder(endpoint)
            .timeout(config.timeout())
            .header("authorization", "Bearer " + config.apiKey())
            .header("content-type", "application/json")
            .header("accept", "application/json")
            .POST(
                HttpRequest.BodyPublishers.ofString(requestBody(rendered), StandardCharsets.UTF_8))
            .build();

    final HttpResponse<String> response;
    try {
      response =
          httpClient.send(request, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
    } catch (final IOException e) {
      throw new MailTransportException(
          "Resend request to " + endpoint + " failed: " + e.getMessage(), e);
    } catch (final InterruptedException e) {
      // Restoring the flag BEFORE throwing is load-bearing, not tidiness: HttpClient.send
      // consumes the interrupt to unwind its own wait, so if this class does not put it back,
      // a caller's own shutdown check downstream never sees it and the interrupt is lost for
      // good. Swallowing it here would be the actual bug.
      Thread.currentThread().interrupt();
      throw new MailTransportException("interrupted while waiting for Resend to respond", e);
    }

    if (response.statusCode() < 200 || response.statusCode() >= 300) {
      throw new MailTransportException(
          "Resend answered " + response.statusCode() + ": " + truncate(response.body()),
          response.statusCode());
    }
  }

  @Override
  public String toString() {
    return "ResendApiMailer[" + config + "]";
  }

  private String requestBody(final RenderedMail rendered) {
    final StringBuilder json = new StringBuilder();
    // A message's own sender wins over the config's, for the same reason its own Reply-To does:
    // the per-message identity is the more specific statement. Neither address is this library's
    // — one is the consumer's configuration, the other the consumer's data.
    final Sender sender = rendered.sender();
    final String senderEmail = sender != null ? sender.email() : config.senderEmail();
    final String senderName = sender != null ? sender.name() : config.senderName();
    json.append("{\"from\":");
    Json.appendString(json, fromAddress(senderEmail, senderName));
    json.append(",\"to\":[");
    Json.appendString(json, rendered.recipient());
    json.append("]");
    // The Mail's own replyTo, carried through unchanged by RenderedMail, takes precedence; the
    // config's is the fallback for a message that set none. See the class javadoc.
    final String effectiveReplyTo = rendered.hasReplyTo() ? rendered.replyTo() : config.replyTo();
    if (effectiveReplyTo != null) {
      json.append(",\"reply_to\":");
      Json.appendString(json, effectiveReplyTo);
    }
    json.append(",\"subject\":");
    Json.appendString(json, rendered.subject());
    json.append(",\"text\":");
    Json.appendString(json, rendered.body());
    // Absent, not empty, for a text-only template: an empty html here would be an HTML body that
    // renders to nothing, which is a blank mail rather than a plain-text one.
    if (rendered.hasHtmlBody()) {
      json.append(",\"html\":");
      Json.appendString(json, rendered.htmlBody());
    }
    appendAttachments(json, rendered);
    appendHeaders(json, rendered);
    json.append("}");
    return json.toString();
  }

  /**
   * Resend's {@code from} is one string, not Brevo's {@code {email,name}} object, so this class
   * writes the RFC 5322 {@code name-addr} format itself: the bare address with no display name,
   * {@code Name <address>} with one. A non-ASCII display name is written here as UTF-8 in the JSON
   * body — it is Resend's job to encode that into the header it sends, not this library's to claim
   * it does.
   */
  private static String fromAddress(final String email, final String name) {
    if (name == null) {
      return email;
    }
    final String display = needsQuoting(name) ? "\"" + escapeForQuotedString(name) + "\"" : name;
    return display + " <" + email + ">";
  }

  private static boolean needsQuoting(final String name) {
    for (int i = 0; i < name.length(); i++) {
      if (NAME_ADDR_SPECIALS.indexOf(name.charAt(i)) >= 0) {
        return true;
      }
    }
    return false;
  }

  private static String escapeForQuotedString(final String name) {
    final StringBuilder escaped = new StringBuilder();
    for (int i = 0; i < name.length(); i++) {
      final char c = name.charAt(i);
      if (c == '\\' || c == '"') {
        escaped.append('\\');
      }
      escaped.append(c);
    }
    return escaped.toString();
  }

  /**
   * Resend's {@code attachments} array: {@code filename} and base64 {@code content}, no media type
   * — Resend derives the type from the filename's extension when {@code content_type} is absent,
   * which is why {@link Attachment#contentType()} reaches SMTP and not this wire. Their
   * account-wide total size limit applies and is not restated in this library; a message over it
   * comes back as a refusal with their own wording.
   */
  private static void appendAttachments(final StringBuilder json, final RenderedMail rendered) {
    if (!rendered.hasAttachments()) {
      return;
    }
    json.append(",\"attachments\":[");
    boolean first = true;
    for (final Attachment attachment : rendered.attachments()) {
      if (!first) {
        json.append(',');
      }
      first = false;
      json.append("{\"filename\":");
      Json.appendString(json, attachment.filename());
      json.append(",\"content\":");
      Json.appendString(json, Base64.getEncoder().encodeToString(attachment.content()));
      json.append("}");
    }
    json.append("]");
  }

  private static void appendHeaders(final StringBuilder json, final RenderedMail rendered) {
    if (!rendered.hasHeaders()) {
      return;
    }
    json.append(",\"headers\":");
    char separator = '{';
    for (final Map.Entry<String, String> header : rendered.headers().entrySet()) {
      json.append(separator);
      separator = ',';
      Json.appendString(json, header.getKey());
      json.append(':');
      Json.appendString(json, header.getValue());
    }
    json.append('}');
  }

  private static String truncate(final String body) {
    if (body == null) {
      return "";
    }
    return body.codePointCount(0, body.length()) <= MAX_ERROR_BODY_LENGTH
        ? body
        : body.substring(0, body.offsetByCodePoints(0, MAX_ERROR_BODY_LENGTH));
  }
}
