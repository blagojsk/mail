# Non-goals

What the library deliberately does not do. A **closed** one is not reopened by a proposal; a **waiting** one names what
would reopen it.

| Non-goal | Status | Why |
|---|---|---|
| Marketing mail, lists, unsubscribe handling | Closed | Transactional mail is a message a user's own action caused. Marketing mail is a different product with consent law attached; a consumer that needs it needs a marketing tool, not this contract widened. |
| Provider-side templates | Closed | Wording held by a provider splits a message across two systems that version independently, and `RecordingMailer` could not render it, so the product that sends it could not test it. |
| Formatting helpers (dates, money, numbers) | Closed | Values are substituted as strings the consumer already formatted. Conventions differ between consumers, a helper here would impose one, and the value that reaches a template is the one the consumer's own tests pin. |
| Webhooks, bounce handling, delivery reporting | Waiting | An API mailer reports what the provider answered synchronously. Reopens for a consumer with somewhere to receive and read delivery events, once it is decided whose event shape (Brevo's or Resend's) the library adopts. |
| Retries and queueing | Waiting | A transport failure is returned once. Retrying is a decision about duplicate delivery: without an idempotency mechanism a retry is a second mail, not a second attempt. Reopens when a message key the provider honours exists, or a consumer's own outbox provides one. |
