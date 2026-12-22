# PaisaPilot AI — Personal Finance Copilot

PaisaPilot is a conversational finance assistant built on Cloudflare. It helps users understand spending, set a monthly budget, track a savings goal, and ask questions about their transactions. It is intentionally a demo: it does not connect to a bank or process payments.

## Assignment requirements

| Requirement | Implementation |
|---|---|
| LLM | Meta Llama 3.3 70B Instruct (FP8 Fast) through the Workers AI binding |
| Workflow / coordination | Cloudflare Worker routes requests to a session-specific Durable Object |
| User input | Responsive browser chat UI served by Workers Static Assets |
| Memory / state | Durable Object SQLite-backed storage persists chat history, budget, savings goal, and transactions |

## Features

- Chat with Llama 3.3 about spending and budgeting.
- Persistent conversation history across page reloads.
- A separate Durable Object per browser session.
- Editable monthly budget and savings goal.
- Add transactions and ask the assistant to analyze them.
- Category totals are calculated by application code and passed to the model as context.
- Clear conversation without deleting the saved profile or transactions.
- Responsive dashboard with a demo transaction ledger.
- Input validation, bounded message history, and server-side model invocation.

## Architecture

```text
Browser (HTML / CSS / JavaScript)
        |
        | /api/* requests + session ID
        v
Cloudflare Worker (src/index.ts)
        |
        | FINANCE_AGENT.idFromName(sessionId)
        v
FinanceAgent Durable Object (one per session)
        |                         |
        |                         +--> Durable Object SQLite storage
        |                              - conversation history
        |                              - budget and savings goal
        |                              - transaction records
        |
        +--> Workers AI binding
             @cf/meta/llama-3.3-70b-instruct-fp8-fast
```

The Worker is the API gateway and coordinator. The Durable Object provides a single-writer session boundary and durable state. The model receives the recent conversation, user preferences, transaction records, and totals computed by the application. It does not get direct access to storage or arbitrary tools.

## Run locally

Prerequisites: Node.js 20+, npm, and a Cloudflare account with Workers AI enabled.

```bash
cd cloudflare-ai-wallet-copilot
npm install
npx wrangler login
npm run dev
```

Workers AI requests execute on Cloudflare's network, including during local development. They may incur usage charges.

## Deploy

```bash
cd cloudflare-ai-wallet-copilot
npm install
npx wrangler login
npm run deploy
```

The first deployment provisions the Durable Object class and Workers AI binding from `wrangler.jsonc`. Open the deployment URL printed by Wrangler.

## API

Every endpoint except the health check requires a `sessionId` query parameter (8–80 alphanumeric, underscore, or hyphen characters).

- `GET /api/health` — service health and model identifier.
- `GET /api/history?sessionId=...` — returns saved history, profile, and transactions.
- `POST /api/chat?sessionId=...` — body: `{"message":"..." }`.
- `POST /api/profile?sessionId=...` — body: `{"monthlyBudget":30000,"savingsGoal":10000}`.
- `POST /api/transactions?sessionId=...` — body: `{"merchant":"Cafe","category":"Food & Drink","amount":250}`.
- `DELETE /api/history?sessionId=...` — clears chat history only.

## Notes and trade-offs

- Session IDs are generated in the browser and stored in localStorage. This is a lightweight demo identity mechanism, not production authentication. Add Cloudflare Access or an authenticated identity provider before storing real financial information.
- Demo transactions are seeded for first-time sessions so the application is useful immediately. Adding a transaction persists a session-specific transaction list.
- The application stores the last 60 chat messages and sends at most the latest 16 prior messages to the model.
- The UI labels seeded records as demo data. No bank credentials, payment credentials, or real account balances are collected.
- The model is instructed not to invent missing financial facts and not to provide regulated investment recommendations. AI output should still be verified.
- For production, add authentication, per-user authorization, rate limiting, stronger origin controls, observability, and automated Worker tests.

## Project layout

```text
cloudflare-ai-wallet-copilot/
├── public/
│   ├── app.js
│   ├── index.html
│   └── styles.css
├── src/
│   ├── finance-agent.ts
│   └── index.ts
├── package.json
├── tsconfig.json
└── wrangler.jsonc
```

## References

- [Cloudflare Agents](https://developers.cloudflare.com/agents/)
- [Workers AI](https://developers.cloudflare.com/workers-ai/)
- [Llama 3.3 70B Instruct FP8 Fast](https://developers.cloudflare.com/workers-ai/models/llama-3.3-70b-instruct-fp8-fast/)
- [Durable Objects](https://developers.cloudflare.com/durable-objects/)
