package net.simonovski.mail;

/**
 * Who one message appears to come from: an address, and optionally the name a recipient's client
 * shows instead of it.
 *
 * <p>Optional per {@link Mail}. Without one, the transport's own configured From applies — which is
 * what every message did before this existed and what most consumers want. With one, this message
 * alone is sent as that identity.
 *
 * <p><strong>This is not a default From living in the library.</strong> The rule that no product
 * wording ships here is intact: there is no address in this file, no display name, and no fallback
 * to one. A {@code Sender} is a value a consumer constructs from its own data, for one message, and
 * hands in — the same relationship the library has with a subject or a recipient. The case it
 * exists for is an application serving many organisations from one process, where "who this mail is
 * from" is a row in the consumer's database rather than a line in a deployment's configuration.
 *
 * <p>Whether a relay will accept a given From is the relay's decision, and SPF, DKIM and DMARC are
 * the consumer's to arrange for whatever domains it sends as. This library only writes what it was
 * given.
 *
 * @param email the address the message is from; the same refusal as a recipient's, control
 *     characters included, because a From header is a header too
 * @param name the display name, or {@code null} for none — a blank string normalises to {@code
 *     null}, and a control character in it is refused for the same reason
 */
public record Sender(String email, String name) {

  public Sender {
    email = Addresses.address(email, "sender email");
    name =
        name == null || name.isBlank() ? null : Addresses.noControlCharacters(name, "sender name");
  }

  /** An address with no display name; the recipient's client shows the address itself. */
  public static Sender of(final String email) {
    return new Sender(email, null);
  }

  /** An address shown under a name. */
  public static Sender of(final String email, final String name) {
    return new Sender(email, name);
  }

  public boolean hasName() {
    return name != null;
  }
}
