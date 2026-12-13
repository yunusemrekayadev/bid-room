# Bid Room

A bilingual demo for receiving sealed tenders. Suppliers submit one proposal per tender and receive a dated receipt. Committee members can open proposal terms after the deadline. All tenders and supplier names are fictional.

![Bid Room desktop showing active tenders and the sealed proposal form](docs/bid-room-desktop.png)

<details>
<summary>Turkish mobile workspace</summary>

<img src="docs/bid-room-mobile-tr.png" alt="Turkish Bid Room mobile view with the submission deadline and the sealed review notice" width="390">

</details>

## Features

- Browse tender briefs and deadline status in English and Turkish.
- Sign in as either of two demo suppliers or as the reviewing committee.
- Seal the bid price, delivery days, and summary with AES-256-GCM. A supplier receives a receipt with its ID and server timestamp.
- Enforce a strict submission cutoff using the PostgreSQL clock. Committee access begins at the deadline.
- Record accepted submissions and successful committee openings without storing proposal terms in the audit table.
- Retry a submission with the same request ID and terms to recover the original receipt.

## Architecture

| Layer | Technology | Decision |
| --- | --- | --- |
| Portal | PHP 8.5, Laravel 13 and Blade | Server-rendered bilingual forms, CSRF protection, and encrypted server-side sessions. |
| Bid service | Go, pgx and standard crypto packages | The internal API enforces role checks, deadline admission, authenticated encryption and receipt replay. |
| Persistence | PostgreSQL 18 | Bid rows contain ciphertext, metadata and a keyed retry fingerprint. Acceptance and audit records commit together. |
| Delivery | Docker Compose and GitHub Actions | Compose isolates the database and API. CI verifies PHP, Go and the complete browser workflow. |

```mermaid
flowchart LR
    Browser[Supplier or committee browser] --> Portal[Laravel and Blade portal]
    Portal -->|Internal authenticated requests| Go[Go bid service]
    Go -->|Validate role and database time| DB[(PostgreSQL)]
    Go -->|Seal or open proposal terms| Crypto[AES-256-GCM]
    DB --> Audit[Receipt and access history]
```

The API locks the tender row before admission or review. An atomic admission statement captures a single PostgreSQL timestamp and uses it for both the strict `received_at < closes_at` check and the receipt. This check runs after lock acquisition, so a request waiting behind another transaction cannot rely on its earlier arrival time. Review checks the database clock after taking the same lock and can decrypt only when it reaches the deadline. [PostgreSQL clock functions](https://www.postgresql.org/docs/18/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT) · [PostgreSQL row locks](https://www.postgresql.org/docs/18/explicit-locking.html)

Ciphertext is bound to the tender, bidder and receipt ID by associated data. The Go service alone receives the encryption key. An independent HMAC key derived from it authenticates request fingerprints so repeat checks avoid storing plaintext prices or summaries. The demo protects against early access through its application roles and protects bid terms in a database-only disclosure. Access to the running Go service, its secrets, or an administrative deadline override is outside that boundary. [Go authenticated encryption](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce)

## Database

```mermaid
erDiagram
    TENDER ||--o{ SEALED_BID : receives
    TENDER ||--o{ AUDIT_EVENT : tracks
    SEALED_BID o|--o{ AUDIT_EVENT : references
    TENDER {
        text id PK
        timestamptz closes_at
    }
    SEALED_BID {
        uuid id PK
        text tender_id FK
        text bidder
        timestamptz received_at
        bytea ciphertext
        bytea fingerprint
    }
    AUDIT_EVENT {
        bigint id PK
        text tender_id FK
        text actor
        text action
        uuid receipt_id FK
        timestamptz occurred_at
    }
```

Compose applies [the schema](db/schema.sql), [demo tenders](db/seed.sql), and [database grants](db/roles.sql) in one transaction. Only the Laravel portal is published on localhost. The gateway database role can read and insert bid or audit rows. It can take a tender lock and has no permission to update its deadline.

## Run locally

1. Copy [`.env.example`](.env.example) to `.env`.
2. Set distinct PostgreSQL passwords and three access codes of at least 24 characters. Generate `BID_MASTER_KEY` as 32 random bytes encoded as hex and `APP_KEY` as 32 different random bytes in the `base64:...` format. Keep the encryption key with the database across restarts.
3. Run `docker compose up --build -d --wait`.
4. Open the [English portal](http://127.0.0.1:4225/en) or the [Turkish portal](http://127.0.0.1:4225/tr).

These sample access codes can be assigned in a local demo.

| Environment variable | Demo role | Example value |
| --- | --- | --- |
| `BIDDER_A_CODE` | Blue Cedar supplier | `bluecedar-local-demo-2026` |
| `BIDDER_B_CODE` | Quill Works supplier | `quillworks-local-demo-2026` |
| `REVIEWER_CODE` | Committee | `committee-local-demo-2026` |

The database seeds two open tenders and one closed tender. The browser tests create a separate live tender, submit a proposal, and advance its cutoff in PostgreSQL to exercise the complete review flow.

## Tests and environments

```sh
docker compose --profile verify run --rm --no-deps --build verify
npm ci
npx playwright install chromium
npm run test:e2e
```

Go tests cover cryptographic authentication, role checks, the exact deadline boundary, a transaction blocked past cutoff, receipt isolation, the first authorized opening and concurrent retries. Playwright checks the real Laravel and Go integration, CSRF, language switching, mobile layout and an axe scan. Run the browser suite against a disposable Compose database. It uses local database administrative access to create and close its own fixture, and removes that fixture afterward.

Pushes to `main`, `dev`, and `test` run CI. Each successful branch run publishes the two container images and test reports and records the verified revision in its GitHub Environment.

## Future work

- Add organization-scoped identity, reviewer approval and key management for hosted use.
- Add an append-only audit export with independent verification.
- Support structured line items and submission attachments.

## License

Application code is [MIT](LICENSE). Bundled fonts use the SIL Open Font License. [DM Sans](portal/public/fonts/DM-Sans-LICENSE.txt) · [Instrument Serif](portal/public/fonts/Instrument-Serif-LICENSE.txt)
