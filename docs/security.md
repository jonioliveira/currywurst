# Security Assessment: Currywurst Machine API

## Threat Model

The system is a payment API deployed across multiple partner offices. The threat model assumes:

- The network between terminals and the server is hostile (untrusted).
- Individual terminals may be compromised or operated by a malicious actor.
- Real money is involved — financial fraud is a realistic attack goal.

---

## Top Risks, Mitigations, and Priority

### 1. No Authentication or Terminal Identity (Priority: Critical)

**Risk.** Any host that can reach the server can call `POST /pay`. A compromised or
rogue terminal can drain the register by repeatedly inserting large denominations and
requesting change, or craft requests to trigger denial of service.

**Mitigation.**
- Deploy mutual TLS (mTLS): each terminal holds a client certificate issued by an
  internal CA; the server validates it on every connection. This simultaneously
  authenticates the terminal and encrypts the channel.
- Alternatively, issue each terminal a shared secret (API key in a request header)
  as a lighter-weight first step, but upgrade to mTLS for production — API keys can
  be extracted from a compromised terminal whereas mTLS private keys can be stored in
  hardware (TPM/secure enclave).
- Include `terminal_id` in every request and log it with every transaction for audit.

**Implement first because** unauthenticated endpoints are the widest blast radius: they
make every other risk worse. mTLS also closes the eavesdropping vector for free.

---

### 2. Replay Attacks (Priority: High)

**Risk.** A network attacker who captures a valid `POST /pay` request can replay it.
Each replayed request would trigger another payment and potentially drain the register.

**Mitigation.**
- Require clients to include an idempotency key (`X-Idempotency-Key: <uuid>`) in every
  request. The server records processed keys with a TTL (e.g. 5 minutes in Redis or an
  in-memory LRU cache). A duplicate key within the TTL returns the cached result without
  processing the payment again.
- Combine with request timestamps and reject requests older than the TTL window.

---

### 3. Register Drain via High-Rate Requests (Priority: High)

**Risk.** A compromised terminal (or buggy client) floods the API, exhausting the
register inventory and making the machine unavailable to legitimate customers.

**Mitigation.**
- Rate-limit per `terminal_id` (or per client certificate CN): e.g. 10 requests/second,
  with a burst allowance. Implement at the HTTP layer using a token-bucket; reject
  excess with `429 Too Many Requests`.
- Alert when the total register inventory falls below a configurable threshold (e.g.
  fewer than 20 coins remaining) — this is both a fraud signal and an operational signal.

---

### 4. Input Manipulation (Priority: Medium)

**Risk.** A compromised terminal sends crafted denomination strings, negative prices, or
oversized payloads to probe for parsing vulnerabilities or trigger unexpected server
behaviour.

**Mitigation (implemented).**
- All denomination strings are validated against an allowlist; unknown values return 400.
- `price_cents` is validated as non-negative before any processing.
- Request body is limited to 4 KB via `http.MaxBytesReader` to prevent memory exhaustion
  from oversized payloads.

---

### 5. No TLS on the Wire (Priority: Critical, covered by #1)

If mTLS is not yet in place, at minimum terminate TLS at a reverse proxy (nginx, Caddy,
or a cloud load balancer) in front of the service. Cleartext HTTP over a hostile network
exposes payment data and makes replay/MITM trivial.

---

### 6. Audit Log Integrity

**Risk.** If server logs can be tampered with by an attacker who gains access to the
host, there is no forensic trail.

**Mitigation.** Ship structured logs to an append-only external sink (e.g. a SIEM,
CloudWatch, Loki with immutable storage). The current implementation emits JSON logs to
stdout; a sidecar log shipper (Fluentd, Vector) handles delivery.

---

## Production Monitoring for Abuse Detection

| Signal | Threshold / Pattern | Interpretation |
|---|---|---|
| `cannot_make_change` error rate | Spike above baseline | Possible register drain attack; also a legitimate operational alert |
| Requests per terminal per minute | > 2× normal P95 | Rate-limiting trigger; potential DoS or compromised terminal |
| Failed authentication (mTLS handshake errors) | Any sustained rate | Scanning / credential probing |
| Register inventory below threshold | < 20 total coins | Drain in progress or restocking needed |
| Unusual `price_cents` distribution | All-zero or all-max prices | Manipulation attempt |
| Idempotency key collisions | Rising count | Replay attack in progress |

The key insight: monitor the *shape* of traffic, not just the error rate. Legitimate
vending-machine usage has a narrow price distribution and low request rate. Deviations
are almost always significant.
