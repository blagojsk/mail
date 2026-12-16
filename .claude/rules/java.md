# Java

## Build

- The reactor compiles with `--release` at the repository's Java (`maven.compiler.release` in `java/pom.xml`).
- Point `JAVA_HOME` at that Java for Maven (on macOS, `JAVA_HOME=$(/usr/libexec/java_home -v 25)`); `java` on PATH may
  be older. Build the whole reactor and read Maven's own exit code: never a single-module build, or `-pl` without
  `-am`. Never two Maven builds in one tree.
- `spotless:check` (google-java-format) runs at `validate`, in the same build as the tests, so the tree it passes is
  the tree tested.
- The `release` profile signs with GPG and publishes to Maven Central; only the release workflow activates it.

## Style

- No Lombok: records, plain Java, `final` parameters.
- No empty line between a statement and a closing bracket, or between two closing brackets. One name per concept.
- Prefer `forEach` or streams to `for`. Private methods at the bottom.

## Spring

- Spring is `<optional>`; a plain-Java consumer never needs it.
- An autoconfiguration switches on a bound property being non-blank, never on `@ConditionalOnProperty`, which counts a
  present but empty property as set.

## Tests

- 90% line and 80% branch coverage (JaCoCo) per module. Floors only go up; unreachable code is deleted, not excluded.
- Assert the wire, never a round trip. No live provider: WireMock or an in-process SMTP server.

## Dependencies

- `mail-core` has no mandatory runtime dependency. `mail-smtp` depends on `jakarta.mail-api`, with `angus-mail` at
  runtime scope.
