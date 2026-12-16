package net.simonovski.mail.smtp;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.KeyStore;
import java.util.ArrayList;
import java.util.Base64;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicInteger;
import javax.net.ssl.KeyManagerFactory;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.TrustManagerFactory;

/**
 * An in-process SMTP server that records exactly the bytes it receives, the counterpart of the
 * go-smtp server of the Go suite. STARTTLS uses a throwaway certificate for 127.0.0.1 and localhost
 * that keytool writes at start-up, so no key is committed.
 */
final class TestSmtpServer implements AutoCloseable {

  record Delivery(
      String mailFrom,
      List<String> recipients,
      byte[] data,
      boolean tls,
      String authIdentity,
      String authMechanism,
      boolean authOverTls) {

    String dataText() {
      return new String(data, StandardCharsets.UTF_8);
    }
  }

  static final class Builder {
    String username;
    String password;
    List<String> mechanisms = List.of("PLAIN", "LOGIN");
    boolean startTls;
    boolean insecureAuth;
    boolean requireAuth;
    String refuseAt = "";
    String certificateName = "localhost";

    Builder auth(final String username, final String password) {
      this.username = username;
      this.password = password;
      return this;
    }

    Builder mechanisms(final String... mechanisms) {
      this.mechanisms = List.of(mechanisms);
      return this;
    }

    Builder startTls() {
      this.startTls = true;
      return this;
    }

    Builder insecureAuth() {
      this.insecureAuth = true;
      return this;
    }

    Builder requireAuth() {
      this.requireAuth = true;
      return this;
    }

    Builder refuseAt(final String stage) {
      this.refuseAt = stage;
      return this;
    }

    Builder certificateFor(final String name) {
      this.certificateName = name;
      return this;
    }

    TestSmtpServer start() throws Exception {
      return new TestSmtpServer(this);
    }
  }

  static Builder server() {
    return new Builder();
  }

  private final Builder settings;
  private final ServerSocket socket;
  private final SSLContext serverContext;
  private final SSLContext clientTrust;
  private final List<Delivery> deliveries = new CopyOnWriteArrayList<>();
  private final AtomicInteger connections = new AtomicInteger();
  private final AtomicInteger authAttempts = new AtomicInteger();
  private final List<Socket> open = new CopyOnWriteArrayList<>();

  private TestSmtpServer(final Builder settings) throws Exception {
    this.settings = settings;
    if (settings.startTls) {
      final KeyStore keys = generateKeys(settings.certificateName);
      final KeyManagerFactory kmf =
          KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm());
      kmf.init(keys, "changeit".toCharArray());
      serverContext = SSLContext.getInstance("TLS");
      serverContext.init(kmf.getKeyManagers(), null, null);
      final KeyStore trust = KeyStore.getInstance("PKCS12");
      trust.load(null, null);
      trust.setCertificateEntry("server", keys.getCertificate("server"));
      final TrustManagerFactory tmf =
          TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm());
      tmf.init(trust);
      clientTrust = SSLContext.getInstance("TLS");
      clientTrust.init(null, tmf.getTrustManagers(), null);
    } else {
      serverContext = null;
      clientTrust = null;
    }
    socket = new ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"));
    final Thread acceptor = new Thread(this::accept, "test-smtp-accept");
    acceptor.setDaemon(true);
    acceptor.start();
  }

  int port() {
    return socket.getLocalPort();
  }

  SSLContext clientTrust() {
    return clientTrust;
  }

  List<Delivery> deliveries() {
    return List.copyOf(deliveries);
  }

  Delivery onlyDelivery() {
    if (deliveries.size() != 1) {
      throw new AssertionError("expected one delivery, got " + deliveries.size());
    }
    return deliveries.get(0);
  }

  int connections() {
    return connections.get();
  }

  int authAttempts() {
    return authAttempts.get();
  }

  @Override
  public void close() throws IOException {
    socket.close();
    for (final Socket s : open) {
      try {
        s.close();
      } catch (final IOException ignored) {
        // best effort: the test is over
      }
    }
  }

  private void accept() {
    while (!socket.isClosed()) {
      try {
        final Socket client = socket.accept();
        connections.incrementAndGet();
        open.add(client);
        final Thread t = new Thread(() -> serve(client), "test-smtp-session");
        t.setDaemon(true);
        t.start();
      } catch (final IOException e) {
        return;
      }
    }
  }

  private static KeyStore generateKeys(final String name) throws Exception {
    final Path dir = Files.createTempDirectory("smtp-test-keys");
    final Path file = dir.resolve("server.p12");
    final String keytool =
        Path.of(System.getProperty("java.home"), "bin", "keytool").toAbsolutePath().toString();
    final Process process =
        new ProcessBuilder(
                keytool,
                "-genkeypair",
                "-alias",
                "server",
                "-keyalg",
                "EC",
                "-groupname",
                "secp256r1",
                "-dname",
                "CN=" + name,
                "-ext",
                "SAN=dns:" + name + (name.equals("localhost") ? ",ip:127.0.0.1" : ""),
                "-validity",
                "2",
                "-storetype",
                "PKCS12",
                "-keystore",
                file.toString(),
                "-storepass",
                "changeit")
            .redirectErrorStream(true)
            .start();
    final String output = new String(process.getInputStream().readAllBytes());
    if (process.waitFor() != 0) {
      throw new IllegalStateException("keytool failed: " + output);
    }
    final KeyStore keys = KeyStore.getInstance("PKCS12");
    try (InputStream in = Files.newInputStream(file)) {
      keys.load(in, "changeit".toCharArray());
    }
    Files.deleteIfExists(file);
    Files.deleteIfExists(dir);
    return keys;
  }

  private void serve(final Socket plain) {
    Session session = null;
    try {
      session = new Session(plain);
      session.run();
    } catch (final IOException ignored) {
      // a client that hangs up mid-conversation is a normal ending
    } finally {
      try {
        (session == null ? plain : session.socket).close();
      } catch (final IOException ignored) {
        // already closed
      }
    }
  }

  private final class Session {
    private Socket socket;
    private InputStream in;
    private OutputStream out;
    private boolean tls;
    private String authIdentity = "";
    private String authMechanism = "";
    private boolean authOverTls;
    private String mailFrom;
    private final List<String> recipients = new ArrayList<>();

    Session(final Socket socket) throws IOException {
      use(socket);
    }

    private void use(final Socket s) throws IOException {
      this.socket = s;
      this.in = s.getInputStream();
      this.out = s.getOutputStream();
    }

    void run() throws IOException {
      reply("220 localhost ESMTP ready");
      String line;
      while ((line = readLine()) != null) {
        final String upper = line.toUpperCase(java.util.Locale.ROOT);
        if (upper.startsWith("EHLO") || upper.startsWith("HELO")) {
          ehlo();
        } else if (upper.equals("STARTTLS") && settings.startTls && !tls) {
          reply("220 2.0.0 Ready to start TLS");
          final SSLSocket ssl =
              (SSLSocket)
                  serverContext
                      .getSocketFactory()
                      .createSocket(socket, null, socket.getPort(), true);
          ssl.setUseClientMode(false);
          ssl.startHandshake();
          open.add(ssl);
          use(ssl);
          tls = true;
          mailFrom = null;
          recipients.clear();
        } else if (upper.startsWith("AUTH ")) {
          auth(line.substring(5).trim());
        } else if (upper.startsWith("MAIL FROM:")) {
          if (settings.requireAuth && authIdentity.isEmpty()) {
            reply("530 5.7.0 Authentication required");
          } else if (settings.refuseAt.equals("mail")) {
            reply("550 5.7.1 sender refused");
          } else {
            mailFrom = address(line.substring(10));
            reply("250 2.0.0 OK");
          }
        } else if (upper.startsWith("RCPT TO:")) {
          if (settings.refuseAt.equals("rcpt")) {
            reply("550 5.1.1 recipient refused");
          } else {
            recipients.add(address(line.substring(8)));
            reply("250 2.0.0 OK");
          }
        } else if (upper.equals("DATA")) {
          if (settings.refuseAt.equals("data")) {
            reply("550 5.7.1 data refused");
          } else {
            reply("354 Go ahead");
            final byte[] data = readData();
            deliveries.add(
                new Delivery(
                    mailFrom,
                    List.copyOf(recipients),
                    data,
                    tls,
                    authIdentity,
                    authMechanism,
                    authOverTls));
            mailFrom = null;
            recipients.clear();
            reply("250 2.0.0 OK queued");
          }
        } else if (upper.equals("RSET")) {
          mailFrom = null;
          recipients.clear();
          reply("250 2.0.0 OK");
        } else if (upper.equals("NOOP")) {
          reply("250 2.0.0 OK");
        } else if (upper.equals("QUIT")) {
          reply("221 2.0.0 Bye");
          return;
        } else {
          reply("502 5.5.2 command not recognised");
        }
      }
    }

    private void ehlo() throws IOException {
      final List<String> lines = new ArrayList<>(List.of("localhost", "PIPELINING", "8BITMIME"));
      if (settings.startTls && !tls) {
        lines.add("STARTTLS");
      }
      final boolean authOffered =
          settings.username != null && (!settings.startTls || tls || settings.insecureAuth);
      if (authOffered) {
        lines.add("AUTH " + String.join(" ", settings.mechanisms));
      }
      for (int i = 0; i < lines.size(); i++) {
        reply("250" + (i == lines.size() - 1 ? " " : "-") + lines.get(i));
      }
    }

    private void auth(final String argument) throws IOException {
      authAttempts.incrementAndGet();
      final String[] parts = argument.split(" ", 2);
      final String mechanism = parts[0].toUpperCase(java.util.Locale.ROOT);
      if (settings.username == null || !settings.mechanisms.contains(mechanism)) {
        reply("504 5.5.4 unrecognised mechanism");
        return;
      }
      String user;
      String password;
      if (mechanism.equals("PLAIN")) {
        String initial = parts.length > 1 ? parts[1] : null;
        if (initial == null) {
          reply("334 ");
          initial = readLine();
        }
        final String[] fields =
            new String(Base64.getDecoder().decode(initial), StandardCharsets.UTF_8).split("\0", -1);
        user = fields[1];
        password = fields[2];
      } else if (mechanism.equals("LOGIN")) {
        reply(
            "334 "
                + Base64.getEncoder().encodeToString("Username:".getBytes(StandardCharsets.UTF_8)));
        user = new String(Base64.getDecoder().decode(readLine()), StandardCharsets.UTF_8);
        reply(
            "334 "
                + Base64.getEncoder().encodeToString("Password:".getBytes(StandardCharsets.UTF_8)));
        password = new String(Base64.getDecoder().decode(readLine()), StandardCharsets.UTF_8);
      } else {
        reply("504 5.5.4 unsupported");
        return;
      }
      if (user.equals(settings.username) && password.equals(settings.password)) {
        authIdentity = user;
        authMechanism = mechanism;
        authOverTls = tls;
        reply("235 2.7.0 Authentication succeeded");
      } else {
        reply("535 5.7.8 Authentication credentials invalid");
      }
    }

    private String address(final String text) {
      final String t = text.trim();
      final int open = t.indexOf('<');
      final int close = t.indexOf('>');
      return open >= 0 && close > open ? t.substring(open + 1, close) : t.split(" ")[0];
    }

    private void reply(final String line) throws IOException {
      out.write((line + "\r\n").getBytes(StandardCharsets.UTF_8));
      out.flush();
    }

    private String readLine() throws IOException {
      final ByteArrayOutputStream buffer = new ByteArrayOutputStream();
      int c;
      while ((c = in.read()) >= 0) {
        if (c == '\n') {
          final byte[] bytes = buffer.toByteArray();
          final int length =
              bytes.length > 0 && bytes[bytes.length - 1] == '\r' ? bytes.length - 1 : bytes.length;
          return new String(bytes, 0, length, StandardCharsets.UTF_8);
        }
        buffer.write(c);
      }
      return null;
    }

    private byte[] readData() throws IOException {
      final ByteArrayOutputStream data = new ByteArrayOutputStream();
      String line;
      while ((line = readLine()) != null && !line.equals(".")) {
        final String unstuffed = line.startsWith(".") ? line.substring(1) : line;
        data.write(unstuffed.getBytes(StandardCharsets.UTF_8));
        data.write('\r');
        data.write('\n');
      }
      return data.toByteArray();
    }
  }
}
