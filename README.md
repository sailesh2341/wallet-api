# Wallet API

A small REST API for wallet accounts. Amounts and balances are represented as **integer paise**. The implementation uses a concurrency-safe in-memory store, which keeps the core assignment dependency-free and easy to run.

## Requirements

- Go 1.23 or newer

## Run

```bash
go run .
```

The service listens on `http://localhost:8080`. Because this version uses in-memory storage, all accounts and balances are reset when the process stops.

## Test

```bash
go test -race -v ./...
```

## API

All monetary values are integer paise (`10000` means ₹100.00).

### Create an account

```bash
curl -i -X POST http://localhost:8080/accounts
```

### Deposit

```bash
curl -i -X POST http://localhost:8080/accounts/1/deposit \\
  -H 'Content-Type: application/json' \\
  -d '{"amount_paise":10000}'
```

### Read balance

```bash
curl -i http://localhost:8080/accounts/1/balance
```

### Transfer

```bash
curl -i -X POST http://localhost:8080/transfers \\
  -H 'Content-Type: application/json' \\
  -H 'Idempotency-Key: payment-123' \\
  -d '{"from_account_id":1,"to_account_id":2,"amount_paise":4000}'
```

`Idempotency-Key` is optional. Repeating a request with the same key and same payload returns success without applying the transfer again. Reusing the key with a different payload returns `409 Conflict`.

## Design notes

- Money uses `int64` paise; floating-point values are never used.
- A mutex protects the complete debit/credit operation, so concurrent transfers cannot observe or create a partially applied transfer.
- The debit is performed only after checking that the sender has enough funds; an insufficient-funds request leaves both balances unchanged.
- Idempotency keys are associated with their original transfer payload.
- JSON decoding rejects unknown fields, malformed bodies, extra JSON values, and bodies larger than 1 MiB.

## What I would improve with more time

I would replace the in-memory store with SQLite transactions so data survives process restarts and multiple service instances can share state. For a production wallet, I would also introduce an immutable double-entry ledger, structured logging, graceful shutdown, and API-level integration tests for failure scenarios.
