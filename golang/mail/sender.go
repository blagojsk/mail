package mail

import "github.com/blagojsk/mail/golang/mail/internal/check"

// Sender is who one message appears to come from: an address, and optionally the name a
// recipient's client shows instead of it.
//
// Optional per [Mail]. Without one, the transport's own configured From applies, which is what
// every message did before this existed and what most consumers want. With one, this message alone
// is sent as that identity.
//
// This is not a default From living in the library. The rule that no product wording ships here is
// intact: there is no address in this file, no display name, and no fallback to one. A Sender is a
// value a consumer constructs from its own data, for one message, and hands in. The case it exists
// for is an application serving many organisations from one process, where "who this mail is from"
// is a row in the consumer's database rather than a line in a deployment's configuration.
//
// Whether a relay will accept a given From is the relay's decision, and SPF, DKIM and DMARC are the
// consumer's to arrange for whatever domains it sends as. This library only writes what it was
// given.
type Sender struct {
	email string
	name  string
}

// NewSender builds a sender. email gets the same refusal as a recipient's, control characters
// included, because a From header is a header too. name is the display name, or "" for none; a
// blank string means none, and a control character in it is refused for the same reason.
func NewSender(email, name string) (Sender, error) {
	address, err := check.Address(email, "sender email")
	if err != nil {
		return Sender{}, err
	}
	if check.IsBlank(name) {
		return Sender{email: address}, nil
	}
	display, err := check.NoControlCharacters(name, "sender name")
	if err != nil {
		return Sender{}, err
	}
	return Sender{email: address, name: display}, nil
}

// Email is the address the message is from.
func (s Sender) Email() string { return s.email }

// Name is the display name; "" for none. See [Sender.HasName].
func (s Sender) Name() string { return s.name }

// HasName reports whether a display name was given. Without one the recipient's client shows the
// address itself.
func (s Sender) HasName() bool { return s.name != "" }
