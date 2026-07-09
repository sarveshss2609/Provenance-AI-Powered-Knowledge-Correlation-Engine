# Provenance — AI Knowledge Evolution Platform

Answers "why was this decision made?" by correlating GitHub commits, PR
descriptions, and review discussions into a single, citation-backed,
searchable knowledge base — so institutional knowledge doesn't
disappear when a developer leaves.

## What this actually does differently from "ask ChatGPT with code as context"

Pasting code into an LLM only shows it the current state of the code —
it has no memory of *why* it ended up that way. This project ingests
the full history around a change (commit message, PR description, and
crucially the review comments, where the real reasoning usually lives)
and correlates them together, so an answer can be traced back to the
actual discussion that justified a decision — not just an LLM's guess
based on reading the code.

## Architecture

```
GitHub REST API ──▶ Go ingestion ──▶ chunking ──▶ entity extraction
                                                        │
                                            ┌───────────┴───────────┐
                                            ▼                       ▼
                                      embedding                 Postgres
                                      (Qdrant)              (metadata + edges)
                                            │                       │
                                            └───────────┬───────────┘
                                                         ▼
                                              RAG query pipeline
                                    (retrieve → correlate → cite → answer)
                                                         │
                                                         ▼
                                                  React frontend
```

## Cost: $0 by default

Every component defaults to a free option:
- Postgres, Qdrant — self-hosted via Docker Compose
- GitHub API — free (higher rate limit with a free personal access token)
- Embeddings + LLM answers — via **Ollama** running locally (`llama3` +
  `nomic-embed-text`), no API key needed

You can optionally switch to OpenAI for higher-quality answers
(`EMBEDDING_PROVIDER=openai`, `LLM_PROVIDER=openai` in `.env`) — this
costs a few cents to a few dollars total for a semester of use, never
anything close to a subscription.

## Setup

### 1. Start the infrastructure

```bash
docker-compose up -d
```

This starts Postgres and Qdrant. Check they're healthy:
```bash
docker-compose ps
```

### 2. Set up the free local AI models (skip this if using OpenAI instead)

Install [Ollama](https://ollama.com) on your machine, then:
```bash
ollama serve &
ollama pull llama3
ollama pull nomic-embed-text
```

### 3. Configure the backend

```bash
cd backend
cp .env.example .env
# Edit .env if you want a GitHub token (recommended) or OpenAI keys
```

### 4. Run the backend

```bash
cd backend
go mod tidy
go run ./cmd/server
```

You should see `listening on :8080`.

### 5. Run the frontend

```bash
cd frontend
npm install
npm run dev
```

Open the printed localhost URL (usually `http://localhost:5173`).

### 6. Try it out

1. In the left panel, enter a public repo (owner + name) and click
   **Index**. Pick a repo with real PR discussion activity — the demo
   is much more convincing with a real, moderately active open-source
   project than a toy repo with no discussion history.
2. Once indexing completes, ask a question in the chat, e.g. *"why was
   the retry logic changed?"* — adapt to whatever the repo actually
   contains.
3. Check the **Undocumented decisions** panel to see the gap detector
   in action.
4. Use **History of a symbol** to see the full timeline for a specific
   function/struct name.

## Project structure

```
backend/
  cmd/server/          - entrypoint, wires everything together
  internal/
    ingestion/          - GitHub REST client + orchestration pipeline
    chunking/            - turns raw events into embeddable chunks
    entity/               - regex-based symbol/file-path extraction
    embedding/             - embedding provider abstraction (local/OpenAI)
    vectorstore/            - Qdrant HTTP client
    db/                       - Postgres metadata + correlation store
    rag/                       - retrieval + LLM synthesis + confidence scoring
    api/                        - HTTP handlers
    config/                      - env-based configuration
    models/                       - shared data structures

frontend/
  src/
    components/  - IngestPanel, ChatPanel, CitationCard, ConfidenceStamp,
                   EvidenceGraph, GapPanel, SymbolHistoryPanel
    api.js       - REST client for the Go backend
    App.jsx      - three-column layout tying it all together
```

## Known limitations (be upfront about these in a demo/interview)

- **No webhook-based live updates** — this does a one-shot backfill via
  the GitHub REST API rather than listening to live webhooks, since
  webhooks need a publicly reachable server URL. This is a deliberate
  scope decision for a student project, not an oversight — mention it if
  asked, and note that adding webhook ingestion would mean adding an
  HTTP endpoint + a queue (NATS/Redis Streams) to buffer events, which
  the orchestrator's `Run` method could easily be adapted to accept
  incrementally instead of only as a full backfill.
- **If nothing was ever documented, the tool can't recover it.** The gap
  detector turns this into a feature: it flags undocumented decisions
  proactively so teams can address it before it's too late (see
  `db.FindGaps`).
- **Correlation is intentionally lightweight** (regex-based symbol
  extraction, explicit `#123` references, shared-symbol joins) rather
  than a full AST parse — a deliberate tradeoff favoring reliability
  and speed over perfect code understanding, since the goal is linking
  *conversations* to code, not deeply understanding the code itself.
