package net.simonovski.mail.spring;

import java.net.URI;
import java.time.Duration;
import java.util.List;
import java.util.Objects;
import net.simonovski.mail.brevo.BrevoConfig;
import net.simonovski.mail.resend.ResendConfig;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.boot.context.properties.bind.PropertySourcesPlaceholdersResolver;
import org.springframework.boot.context.properties.source.ConfigurationPropertySources;
import org.springframework.core.env.ConfigurableEnvironment;
import org.springframework.core.env.Environment;
import org.springframework.core.env.PropertySource;
import org.springframework.core.env.SystemEnvironmentPropertySource;

/**
 * The whole {@code mail.*} property namespace, in one class.
 *
 * <p>Including the SMTP keys, which nothing in THIS artifact reads — {@code mail-smtp}'s own
 * autoconfiguration does. Splitting them across the two artifacts would be tidier internally and
 * worse for the only person who matters here: an operator setting environment variables should not
 * have to know which jar owns which key, and a properties class that only describes half the
 * namespace makes the IDE's completion and the generated metadata lie by omission.
 *
 * <p>Every value defaults to blank or to a working default, so an application with no mail
 * configuration at all still binds cleanly and boots — see {@link MailAutoConfiguration}.
 *
 * <p>Two spellings bind. The {@code mail.*} properties, with Spring's relaxed binding, from every
 * property source except the system environment. And the exact environment-variable names the Go
 * module's {@code config} package reads, which relaxed binding alone does not deliver ({@code
 * MAIL_START_TLS} maps to {@code mail.start.tls}, not {@code mail.start-tls}): {@code MAIL_FROM},
 * {@code MAIL_REPLY_TO}, {@code MAIL_HOST}, {@code MAIL_PORT}, {@code MAIL_USERNAME}, {@code
 * MAIL_PASSWORD}, {@code MAIL_START_TLS}, {@code MAIL_START_TLS_REQUIRED}, {@code MAIL_TIMEOUT},
 * {@code MAIL_BREVO_API_KEY}, {@code MAIL_BREVO_SENDER_NAME}, {@code MAIL_BREVO_BASE_URL}, {@code
 * MAIL_RESEND_API_KEY}, {@code MAIL_RESEND_SENDER_NAME}, {@code MAIL_RESEND_BASE_URL}. These
 * fifteen are decided by Go's rules alone: the binder never sees the system environment, so a blank
 * value counts as unset, a non-blank one is trimmed and wins over the {@code mail.*} property, and
 * a boolean takes Go's spellings and {@code MAIL_TIMEOUT} takes Go's duration grammar ({@code 10s},
 * {@code 1h30m}, {@code 500ms}, or a bare integer of milliseconds; {@code PT10S} and {@code 10d}
 * are refused). No other relaxed environment spelling ({@code MAIL_STARTTLS}, say) is read. See
 * {@link #from(Environment)}.
 */
public class MailProperties {

  /**
   * The From address on every message. No default: an address is a product's, and a library
   * inventing one would send mail from a domain it does not control. Its absence is also what makes
   * a half-configured deployment detectable — see {@link #fromMissing()}.
   */
  private String from = "";

  /**
   * An optional Reply-To added to every message. {@code from} is often a noreply address, and a
   * recipient who hits reply has to land somewhere read. A message's own {@link
   * net.simonovski.mail.Mail#replyTo()} overrides this.
   */
  private String replyTo = "";

  /** SMTP host. Its presence is what selects the SMTP mailer; read by {@code mail-smtp}. */
  private String host = "";

  private int port = 587;

  private String username = "";

  private String password = "";

  /**
   * Whether to attempt a STARTTLS upgrade at all. On its own this is opportunistic: a server that
   * does not advertise the extension is still spoken to, in the clear. See {@link
   * #isStartTlsRequired()}.
   */
  private boolean startTls = true;

  /**
   * Whether a server that does not offer STARTTLS is refused instead. Off by default, because
   * turning it on changes what an existing deployment does — but it is the setting a relay on port
   * 587 should have, and it needs {@code mail.start-tls} on to mean anything. Read by {@code
   * mail-smtp}.
   */
  private boolean startTlsRequired;

  /** Connect and read timeout for whichever transport is selected. */
  private Duration timeout = Duration.ofSeconds(10);

  private final Brevo brevo = new Brevo();

  private final Resend resend = new Resend();

  /**
   * The properties as this environment spells them: {@code mail.*} bound from every source except
   * the system environment, then every non-blank {@code MAIL_*} variable of the Go module applied
   * on top.
   *
   * @throws IllegalArgumentException if a variable is not a number, a boolean or a Go duration
   */
  public static MailProperties from(final Environment environment) {
    final MailProperties properties = bind(environment);
    properties.apply(environment);
    return properties;
  }

  /**
   * Whether SMTP is fully usable. The host alone is not enough: a deployment that set {@code
   * MAIL_HOST} and forgot {@code MAIL_FROM} would otherwise build a mailer that fails on its first
   * real message rather than at boot, which is strictly worse than not configuring one.
   */
  public boolean smtpConfigured() {
    return !host.isBlank() && !from.isBlank();
  }

  /** The same rule for Brevo: an API key with nothing to send from is not a configuration. */
  public boolean brevoConfigured() {
    return !brevo.getApiKey().isBlank() && !from.isBlank();
  }

  /** The same rule for Resend: an API key with nothing to send from is not a configuration. */
  public boolean resendConfigured() {
    return !resend.getApiKey().isBlank() && !from.isBlank();
  }

  /**
   * Whether both HTTP providers were given a key — judged on the keys ALONE, deliberately not on
   * {@code mail.from}. "Which provider did you mean" is a question a deployment answers wrong the
   * moment it sets both keys, whether or not it also got around to naming a From address; requiring
   * {@code from} here as well would let a two-key, no-from deployment slip past this check and land
   * on the ordinary "nothing configured" fallback instead of the refusal it should get. {@link
   * MailAutoConfiguration} refuses to start on this rather than picking one silently.
   */
  public boolean bothHttpApiKeysConfigured() {
    return !brevo.getApiKey().isBlank() && !resend.getApiKey().isBlank();
  }

  /**
   * A transport was named and {@code mail.from} was not — the one misconfiguration that would
   * otherwise look exactly like "mail is deliberately unconfigured". {@link MailAutoConfiguration}
   * says so out loud rather than falling back in silence.
   */
  public boolean fromMissing() {
    return from.isBlank()
        && (!host.isBlank() || !brevo.getApiKey().isBlank() || !resend.getApiKey().isBlank());
  }

  public BrevoConfig brevoConfig() {
    return BrevoConfig.of(brevo.getApiKey(), from)
        .withSenderName(brevo.getSenderName())
        .withReplyTo(replyTo)
        .withBaseUri(URI.create(brevo.getBaseUrl()))
        .withTimeout(timeout);
  }

  public ResendConfig resendConfig() {
    return ResendConfig.of(resend.getApiKey(), from)
        .withSenderName(resend.getSenderName())
        .withReplyTo(replyTo)
        .withBaseUri(URI.create(resend.getBaseUrl()))
        .withTimeout(timeout);
  }

  public String getFrom() {
    return from;
  }

  public void setFrom(final String from) {
    this.from = from;
  }

  public String getReplyTo() {
    return replyTo;
  }

  public void setReplyTo(final String replyTo) {
    this.replyTo = replyTo;
  }

  public String getHost() {
    return host;
  }

  public void setHost(final String host) {
    this.host = host;
  }

  public int getPort() {
    return port;
  }

  public void setPort(final int port) {
    this.port = port;
  }

  public String getUsername() {
    return username;
  }

  public void setUsername(final String username) {
    this.username = username;
  }

  public String getPassword() {
    return password;
  }

  public void setPassword(final String password) {
    this.password = password;
  }

  public boolean isStartTls() {
    return startTls;
  }

  public void setStartTls(final boolean startTls) {
    this.startTls = startTls;
  }

  public boolean isStartTlsRequired() {
    return startTlsRequired;
  }

  public void setStartTlsRequired(final boolean startTlsRequired) {
    this.startTlsRequired = startTlsRequired;
  }

  public Duration getTimeout() {
    return timeout;
  }

  public void setTimeout(final Duration timeout) {
    this.timeout = timeout;
  }

  public Brevo getBrevo() {
    return brevo;
  }

  public Resend getResend() {
    return resend;
  }

  private static MailProperties bind(final Environment environment) {
    final Binder binder;
    if (environment instanceof ConfigurableEnvironment configurable) {
      final List<PropertySource<?>> sources =
          configurable.getPropertySources().stream()
              .filter(source -> !(source instanceof SystemEnvironmentPropertySource))
              .<PropertySource<?>>map(source -> source)
              .toList();
      binder =
          new Binder(
              ConfigurationPropertySources.from(sources),
              new PropertySourcesPlaceholdersResolver(environment));
    } else {
      binder = Binder.get(environment);
    }
    return binder.bind("mail", MailProperties.class).orElseGet(MailProperties::new);
  }

  private void apply(final Environment env) {
    text(env, "MAIL_FROM", v -> from = v);
    text(env, "MAIL_REPLY_TO", v -> replyTo = v);
    text(env, "MAIL_HOST", v -> host = v);
    text(env, "MAIL_USERNAME", v -> username = v);
    text(env, "MAIL_PASSWORD", v -> password = v);
    text(env, "MAIL_BREVO_API_KEY", v -> brevo.apiKey = v);
    text(env, "MAIL_BREVO_SENDER_NAME", v -> brevo.senderName = v);
    text(env, "MAIL_BREVO_BASE_URL", v -> brevo.baseUrl = v);
    text(env, "MAIL_RESEND_API_KEY", v -> resend.apiKey = v);
    text(env, "MAIL_RESEND_SENDER_NAME", v -> resend.senderName = v);
    text(env, "MAIL_RESEND_BASE_URL", v -> resend.baseUrl = v);
    text(
        env,
        "MAIL_PORT",
        v -> {
          try {
            port = Integer.parseInt(v);
          } catch (final NumberFormatException e) {
            throw new IllegalArgumentException("MAIL_PORT must be a number, was: " + v, e);
          }
        });
    text(env, "MAIL_START_TLS", v -> startTls = flag("MAIL_START_TLS", v));
    text(
        env, "MAIL_START_TLS_REQUIRED", v -> startTlsRequired = flag("MAIL_START_TLS_REQUIRED", v));
    text(
        env,
        "MAIL_TIMEOUT",
        v -> {
          try {
            timeout = GoDuration.parse(v);
          } catch (final IllegalArgumentException e) {
            throw new IllegalArgumentException(
                "MAIL_TIMEOUT must be a duration such as 10s or 500ms, was: " + v, e);
          }
        });
  }

  private static void text(
      final Environment env, final String name, final java.util.function.Consumer<String> into) {
    final String value = raw(env, name);
    if (value != null && !value.isBlank()) {
      into.accept(value.trim());
    }
  }

  private static String raw(final Environment env, final String name) {
    if (!(env instanceof ConfigurableEnvironment configurable)) {
      return env.getProperty(name);
    }
    return configurable.getPropertySources().stream()
        .map(source -> source.getProperty(name))
        .filter(Objects::nonNull)
        .map(Object::toString)
        .findFirst()
        .orElse(null);
  }

  private static boolean flag(final String name, final String value) {
    return switch (value) {
      case "1", "t", "T", "TRUE", "true", "True" -> true;
      case "0", "f", "F", "FALSE", "false", "False" -> false;
      default -> throw new IllegalArgumentException(name + " must be true or false, was: " + value);
    };
  }

  /** {@code mail.brevo.*} — the HTTP API alternative to SMTP. */
  public static class Brevo {

    /** Presence selects the Brevo mailer. Never logged. */
    private String apiKey = "";

    /** The display name beside the From address, blank for none. */
    private String senderName = "";

    /** Overridable for a test server or an outbound proxy, not for another vendor. */
    private String baseUrl = BrevoConfig.DEFAULT_BASE_URI.toString();

    public String getApiKey() {
      return apiKey;
    }

    public void setApiKey(final String apiKey) {
      this.apiKey = apiKey;
    }

    public String getSenderName() {
      return senderName;
    }

    public void setSenderName(final String senderName) {
      this.senderName = senderName;
    }

    public String getBaseUrl() {
      return baseUrl;
    }

    public void setBaseUrl(final String baseUrl) {
      this.baseUrl = baseUrl;
    }
  }

  /** {@code mail.resend.*} — the other HTTP API alternative to SMTP. */
  public static class Resend {

    /** Presence selects the Resend mailer. Never logged. */
    private String apiKey = "";

    /** The display name beside the From address, blank for none. */
    private String senderName = "";

    /** Overridable for a test server or an outbound proxy, not for another vendor. */
    private String baseUrl = ResendConfig.DEFAULT_BASE_URI.toString();

    public String getApiKey() {
      return apiKey;
    }

    public void setApiKey(final String apiKey) {
      this.apiKey = apiKey;
    }

    public String getSenderName() {
      return senderName;
    }

    public void setSenderName(final String senderName) {
      this.senderName = senderName;
    }

    public String getBaseUrl() {
      return baseUrl;
    }

    public void setBaseUrl(final String baseUrl) {
      this.baseUrl = baseUrl;
    }
  }
}
