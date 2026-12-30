# Enron email metrics

The goal is to build a Go service that runs locally, ingests the
[May 2015 Enron email dataset](https://www.cs.cmu.edu/~enron/), and
reports ingestion progress and the ten most frequent senders over HTTP.

## Run locally

With Go 1.26 or later, run `go run ./cmd/enron` from the repository root.
In another terminal, run `curl -i http://localhost:8080/healthz`.
The liveness check returns `200 OK` with an empty body. It only checks
that the HTTP server can respond.

## Planned API

| Method | Path | Purpose |
| --- | --- | --- |
| POST | `/start` | Start downloading and processing the dataset. |
| GET | `/status` | Report whether ingestion has finished and how many messages have been processed. |
| GET | `/top-senders` | Return the ten most frequent senders and their counts after successful ingestion. |

### Ingestion lifecycle

The service starts `idle`. Each accepted start clears progress and rankings
and moves to `running`. A second start while running leaves the run untouched.
Both `completed` and `failed` mean `finished` is true. A failed run keeps its
last progress. Only a completed run has rankings. Either outcome allows a
new run. Each process keeps its own state in memory.

## Proposed counting rules

Each email file counts once. If a message appears in the sender's sent
folder and two recipients' inboxes, it contributes three to the sender's
count. The dataset can assign different Message-IDs to copies with
identical content, so we cannot reliably identify a single send event.

Group messages by the original `From` header value. Some addresses in
the dataset contain consecutive dots, which strict address parsers reject.
Messages with a missing or empty `From` count toward progress and are
excluded from sender rankings. Files with malformed email headers also
count as processed and are tracked separately. They do not contribute to
sender rankings. A read or archive error fails ingestion and discards
partial rankings.

Rank senders by message count, highest first. Break ties by the original
`From` value in ascending, case-sensitive order. Return at most ten senders.
