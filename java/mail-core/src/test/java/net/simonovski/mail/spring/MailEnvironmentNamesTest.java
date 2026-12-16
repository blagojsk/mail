package net.simonovski.mail.spring;

import static org.assertj.core.api.Assertions.assertThat;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.InputStream;
import java.time.Duration;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.function.Function;
import java.util.stream.Stream;
import net.simonovski.mail.LoggingMailer;
import net.simonovski.mail.Mailer;
import net.simonovski.mail.TemplateCatalog;
import net.simonovski.mail.brevo.BrevoApiMailer;
import net.simonovski.mail.resend.ResendApiMailer;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.MethodSource;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.env.StandardEnvironment;
import org.springframework.core.env.SystemEnvironmentPropertySource;

/**
 * Each exact environment name the Go module's config package reads binds, and a blank one is unset.
 * The names are set as given ({@code MAIL_START_TLS}, not {@code mail.start-tls}), in the real
 * system-environment property source: that is the source Spring's relaxed binding also reads.
 */
class MailEnvironmentNamesTest {

  private final ApplicationContextRunner runner =
      new ApplicationContextRunner()
          .withConfiguration(AutoConfigurations.of(MailAutoConfiguration.class))
          .withUserConfiguration(CatalogConfiguration.class);

  private ApplicationContextRunner environment(final String... assignments) {
    final Map<String, Object> variables = new HashMap<>();
    Stream.of(assignments)
        .forEach(
            a -> variables.put(a.substring(0, a.indexOf('=')), a.substring(a.indexOf('=') + 1)));
    return runner.withInitializer(
        context ->
            context
                .getEnvironment()
                .getPropertySources()
                .replace(
                    StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME,
                    new SystemEnvironmentPropertySource(
                        StandardEnvironment.SYSTEM_ENVIRONMENT_PROPERTY_SOURCE_NAME, variables)));
  }

  record Name(String env, String value, Function<MailProperties, Object> read, Object expected) {}

  static Stream<Arguments> names() {
    return Stream.of(
            new Name("MAIL_FROM", "no@example.com", MailProperties::getFrom, "no@example.com"),
            new Name(
                "MAIL_REPLY_TO", "hi@example.com", MailProperties::getReplyTo, "hi@example.com"),
            new Name("MAIL_HOST", "smtp.example.com", MailProperties::getHost, "smtp.example.com"),
            new Name("MAIL_PORT", "2525", MailProperties::getPort, 2525),
            new Name("MAIL_USERNAME", "user", MailProperties::getUsername, "user"),
            new Name("MAIL_PASSWORD", "secret", MailProperties::getPassword, "secret"),
            new Name("MAIL_START_TLS", "false", MailProperties::isStartTls, false),
            new Name("MAIL_START_TLS_REQUIRED", "true", MailProperties::isStartTlsRequired, true),
            new Name("MAIL_TIMEOUT", "30s", MailProperties::getTimeout, Duration.ofSeconds(30)),
            new Name("MAIL_TIMEOUT", "500", MailProperties::getTimeout, Duration.ofMillis(500)),
            new Name("MAIL_TIMEOUT", "250ms", MailProperties::getTimeout, Duration.ofMillis(250)),
            new Name(
                "MAIL_BREVO_API_KEY", "xkeysib-abc", p -> p.getBrevo().getApiKey(), "xkeysib-abc"),
            new Name("MAIL_BREVO_SENDER_NAME", "Acme", p -> p.getBrevo().getSenderName(), "Acme"),
            new Name(
                "MAIL_BREVO_BASE_URL",
                "https://b.test/v3",
                p -> p.getBrevo().getBaseUrl(),
                "https://b.test/v3"),
            new Name("MAIL_RESEND_API_KEY", "re_abc", p -> p.getResend().getApiKey(), "re_abc"),
            new Name("MAIL_RESEND_SENDER_NAME", "Acme", p -> p.getResend().getSenderName(), "Acme"),
            new Name(
                "MAIL_RESEND_BASE_URL",
                "https://r.test",
                p -> p.getResend().getBaseUrl(),
                "https://r.test"))
        .map(n -> Arguments.of(n.env() + "=" + n.value(), n));
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("names")
  void theExactEnvironmentNameBinds(final String label, final Name name) {
    environment(name.env() + "=" + name.value())
        .run(
            context ->
                assertThat(context.getBean(MailProperties.class))
                    .extracting(name.read()::apply)
                    .isEqualTo(name.expected()));
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("names")
  void aBlankValueCountsAsUnset(final String label, final Name name) {
    final MailProperties defaults = new MailProperties();
    environment(name.env() + "=  ")
        .run(
            context ->
                assertThat(context.getBean(MailProperties.class))
                    .extracting(name.read()::apply)
                    .isEqualTo(name.read().apply(defaults)));
  }

  @ParameterizedTest
  @MethodSource("names")
  void anEmptyValueCountsAsUnset(final String label, final Name name) {
    final MailProperties defaults = new MailProperties();
    environment(name.env() + "=")
        .run(
            context ->
                assertThat(context.getBean(MailProperties.class))
                    .extracting(name.read()::apply)
                    .isEqualTo(name.read().apply(defaults)));
  }

  static Stream<Arguments> timeouts() throws Exception {
    try (InputStream in = MailEnvironmentNamesTest.class.getResourceAsStream("/conformance.json")) {
      final List<Arguments> out = new ArrayList<>();
      new ObjectMapper()
          .readTree(in)
          .get("timeout")
          .forEach(c -> out.add(Arguments.of(c.get("input").asText(), c)));
      return out.stream();
    }
  }

  private static List<String> causeMessages(final Throwable failure) {
    final List<String> messages = new ArrayList<>();
    for (Throwable t = failure; t != null; t = t.getCause()) {
      messages.add(String.valueOf(t.getMessage()));
    }
    return messages;
  }

  @ParameterizedTest(name = "{0}")
  @MethodSource("timeouts")
  void mailTimeoutAnswersTheSharedVectors(final String input, final JsonNode vector) {
    environment("MAIL_TIMEOUT=" + input)
        .run(
            context -> {
              if (vector.get("refused") != null) {
                assertThat(context).hasFailed();
                assertThat(causeMessages(context.getStartupFailure()))
                    .contains(
                        "MAIL_TIMEOUT must be a duration such as 10s or 500ms, was: " + input);
              } else {
                assertThat(context.getBean(MailProperties.class).getTimeout())
                    .isEqualTo(Duration.ofNanos(vector.get("expectedNanos").asLong()));
              }
            });
  }

  @Test
  void aValueIsReadLiterallyAndNeverResolvedAsAPlaceholder() {
    environment("MAIL_PASSWORD=a${b}c", "MAIL_FROM=no@example.com")
        .run(
            context -> {
              assertThat(context).hasNotFailed();
              assertThat(context.getBean(MailProperties.class).getPassword()).isEqualTo("a${b}c");
            });
  }

  @Test
  void anEnvironmentNameWinsOverTheMailProperty() {
    environment("MAIL_HOST=env.example.com")
        .withPropertyValues("mail.host=property.example.com")
        .run(
            context ->
                assertThat(context.getBean(MailProperties.class).getHost())
                    .isEqualTo("env.example.com"));
  }

  @Test
  void bootsBindingPostProcessorDoesNotBindTheBeanASecondTime() {
    environment("MAIL_HOST=env.example.com", "MAIL_FROM=  no@example.com ")
        .withUserConfiguration(BindingPostProcessorConfiguration.class)
        .withPropertyValues(
            "mail.host=property.example.com", "mail.from=other@example.com", "mail.port=2525")
        .run(
            context -> {
              final MailProperties properties = context.getBean(MailProperties.class);
              assertThat(properties.getHost()).isEqualTo("env.example.com");
              assertThat(properties.getFrom()).isEqualTo("no@example.com");
              assertThat(properties.getPort()).isEqualTo(2525);
            });
  }

  @Test
  void aNameFromANonEnvironmentSourceWinsWhenBootBindsBeans() {
    runner
        .withUserConfiguration(BindingPostProcessorConfiguration.class)
        .withPropertyValues("mail.host=property.example.com", "MAIL_HOST=other.example.com")
        .run(
            context ->
                assertThat(context.getBean(MailProperties.class).getHost())
                    .isEqualTo("other.example.com"));
  }

  @Test
  void aBlankEnvironmentNameLeavesTheMailProperty() {
    environment("MAIL_HOST=")
        .withPropertyValues("mail.host=property.example.com")
        .run(
            context ->
                assertThat(context.getBean(MailProperties.class).getHost())
                    .isEqualTo("property.example.com"));
  }

  @Test
  void valuesAreTrimmed() {
    environment("MAIL_FROM=  no@example.com  ", "MAIL_PORT= 25 ")
        .run(
            context -> {
              assertThat(context.getBean(MailProperties.class).getFrom())
                  .isEqualTo("no@example.com");
              assertThat(context.getBean(MailProperties.class).getPort()).isEqualTo(25);
            });
  }

  @ParameterizedTest
  @MethodSource("malformed")
  void aMalformedValueFailsStartupNamingTheVariable(final String assignment, final String message) {
    environment(assignment)
        .run(
            context -> {
              assertThat(context).hasFailed();
              assertThat(causeMessages(context.getStartupFailure())).contains(message);
            });
  }

  static Stream<Arguments> malformed() {
    return Stream.of(
        Arguments.of("MAIL_PORT=abc", "MAIL_PORT must be a number, was: abc"),
        Arguments.of("MAIL_START_TLS=maybe", "MAIL_START_TLS must be true or false, was: maybe"),
        Arguments.of(
            "MAIL_START_TLS_REQUIRED=yes",
            "MAIL_START_TLS_REQUIRED must be true or false, was: yes"),
        Arguments.of(
            "MAIL_TIMEOUT=soon",
            "MAIL_TIMEOUT must be a duration such as 10s or 500ms, was: soon"));
  }

  @ParameterizedTest
  @ValueSource(strings = {"1", "t", "T", "TRUE", "true", "True"})
  void goTruthySpellingsAreAccepted(final String truthy) {
    environment("MAIL_START_TLS_REQUIRED=" + truthy)
        .run(
            context ->
                assertThat(context.getBean(MailProperties.class).isStartTlsRequired()).isTrue());
  }

  @ParameterizedTest
  @ValueSource(strings = {"0", "f", "F", "FALSE", "false", "False"})
  void goFalsySpellingsAreAccepted(final String falsy) {
    environment("MAIL_START_TLS=" + falsy)
        .run(context -> assertThat(context.getBean(MailProperties.class).isStartTls()).isFalse());
  }

  @Test
  void aBlankMailHostLeavesTheAppBootingOnTheLoggingMailer() {
    environment("MAIL_HOST=", "MAIL_FROM=no@example.com")
        .run(
            context -> assertThat(context).getBean(Mailer.class).isInstanceOf(LoggingMailer.class));
  }

  @Test
  void theBrevoEnvironmentNamesSelectBrevo() {
    environment("MAIL_BREVO_API_KEY=k", "MAIL_FROM=no@example.com")
        .run(
            context ->
                assertThat(context).getBean(Mailer.class).isInstanceOf(BrevoApiMailer.class));
  }

  @Test
  void theResendEnvironmentNamesSelectResend() {
    environment("MAIL_RESEND_API_KEY=k", "MAIL_FROM=no@example.com")
        .run(
            context ->
                assertThat(context).getBean(Mailer.class).isInstanceOf(ResendApiMailer.class));
  }

  @Test
  void bothEnvironmentKeysRefuseStartup() {
    environment("MAIL_BREVO_API_KEY=k", "MAIL_RESEND_API_KEY=k")
        .run(
            context ->
                assertThat(context)
                    .hasFailed()
                    .getFailure()
                    .rootCause()
                    .hasMessageContaining("Both mail.brevo.api-key and mail.resend.api-key"));
  }

  @Configuration(proxyBeanMethods = false)
  @EnableConfigurationProperties
  static class BindingPostProcessorConfiguration {}

  @Configuration(proxyBeanMethods = false)
  static class CatalogConfiguration {

    @Bean
    TemplateCatalog templateCatalog() {
      return (templateId, locale) -> Optional.empty();
    }
  }
}
