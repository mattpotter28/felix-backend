# Felix Backend — Architecture & Design Specification

**Date:** 2026-03-26
**Status:** Approved

---

## 1. Overview

Felix is an AI-powered personal assistant built around an **autonomous agent** model. It integrates with Claude AI as its reasoning engine and connects to external services (Gmail, Google Calendar, job search) through modular **expert** components. The architecture is designed for two phases:

- **Phase 1 (current):** Text-based API backend — the "brain" — with no hardware dependency
- **Phase 2 (Raspberry Pi):** Voice I/O layer added on top without touching the core

Felix is a **single-user** system. All design decisions — especially around memory and data storage — optimise for depth of personalisation over multi-tenancy.

---

## 2. Design Principles

1. **Clean Architecture** — domain logic has zero external dependencies. Infrastructure is always injected, never imported directly by business logic.
2. **Pipeline abstraction** — input/output is swappable (HTTP now, voice later) without touching the agent.
3. **Orchestrator + Specialists** — Felix (the orchestrator) has full context and memory; expert modules receive only curated, task-relevant context.
4. **No framework lock-in** — no LangChain, LangGraph, or agent frameworks. Felix is the framework.
5. **Test-driven** — tests are written before implementation. Integration tests hit real APIs. No mocks that can diverge from production.

---

## 3. System Architecture

### 3.1 Layers

```
┌─────────────────────────────────────────────┐
│                  API Layer                  │  FastAPI app, routes, DI wiring
├─────────────────────────────────────────────┤
│              Application Layer              │  FelixOrchestrator, ExpertRegistry, AgentSession
├─────────────────────────────────────────────┤
│               Domain Layer                  │  Models, Ports (interfaces), Errors — no I/O
├─────────────────────────────────────────────┤
│            Infrastructure Layer             │  Claude, Postgres, Google APIs, Indeed, Pipelines
└─────────────────────────────────────────────┘
```

The **domain layer** defines interfaces (`ports.py`) that every infrastructure class must implement. The application layer imports only from domain. Infrastructure is wired together exclusively in `api/dependencies.py`.

### 3.2 Project Structure

```
felix-backend/
├── felix/
│   ├── domain/
│   │   ├── models.py        # Message, Response, Memory, Conversation, ToolDefinition, ExpertContext
│   │   ├── ports.py         # Protocols: MemoryStore, ExpertModule, InputPipeline, OutputPipeline, LLMClient
│   │   └── errors.py        # FelixError, UnknownToolError, ExpertExecutionError, MemoryError
│   ├── application/
│   │   ├── agent.py         # FelixOrchestrator — the core agent loop
│   │   ├── registry.py      # ExpertRegistry — tool catalog + dispatch
│   │   └── session.py       # AgentSession — conversation state for one interaction
│   ├── infrastructure/
│   │   ├── claude.py        # ClaudeClient (Anthropic SDK wrapper)
│   │   ├── memory.py        # PostgresMemoryStore (SQLAlchemy)
│   │   ├── experts/
│   │   │   ├── gmail.py         # GmailExpert (google-api-python-client)
│   │   │   ├── calendar.py      # CalendarExpert (google-api-python-client)
│   │   │   └── job_search.py    # JobSearchExpert (httpx + Indeed API)
│   │   └── pipelines/
│   │       └── http.py      # HttpInputPipeline, HttpOutputPipeline
│   └── api/
│       ├── app.py           # FastAPI application factory
│       ├── routes.py        # Route handlers
│       └── dependencies.py  # Dependency injection wiring (single source of truth)
├── tests/
│   ├── unit/
│   │   ├── domain/          # Model validation, schema correctness
│   │   └── application/     # Orchestrator logic with in-memory stubs
│   └── integration/
│       ├── experts/         # Each expert against real APIs (test credentials)
│       └── api/             # Full end-to-end HTTP tests
├── alembic/                 # Database migrations
├── docs/
│   └── spec.md              # This document
├── pyproject.toml           # Dependencies, ruff, mypy (strict), pytest config
├── docker-compose.yml       # Postgres + Redis for local dev and CI
└── .env.example             # All required environment variables
```

---

## 4. Core Agent Loop

**File:** `felix/application/agent.py`

The `FelixOrchestrator` executes the following sequence for every request:

```
1. Receive Message { text, user_id, session_id }
2. Load context:
   a. Recent conversation history (last N turns from Postgres)
   b. Relevant memories (full-text search over semantic memory store)
3. Build Claude request:
   a. System prompt: Felix personality + memory context
   b. Tool list: all registered expert tools (unified catalog from ExpertRegistry)
   c. Message history + current user message
4. Call LLMClient.complete() → Claude response
5. If response contains tool_use blocks:
   a. ExpertRegistry.execute(tool_name, args, context) for each
   b. Append tool results to conversation
   c. Go to step 4 (agentic loop until stop_reason = "end_turn")
6. Extract memories from the completed conversation (lightweight Claude call)
7. Persist: new memories, updated conversation history
8. Return Response { text, session_id }
```

**Key constraint:** The orchestrator never knows which expert handled a tool call. It dispatches by tool name; the registry handles routing. Adding a new expert never requires touching the orchestrator.

---

## 5. Expert Module Interface

**File:** `felix/domain/ports.py`

```python
class ExpertModule(Protocol):
    @property
    def name(self) -> str: ...

    @property
    def description(self) -> str: ...

    def get_tools(self) -> list[ToolDefinition]:
        """Returns Claude-compatible tool schemas."""
        ...

    async def execute(
        self, tool_name: str, args: dict[str, Any], context: ExpertContext
    ) -> ToolResult:
        """Execute a tool. Raises UnknownToolError if tool_name not owned by this expert."""
        ...
```

**`ExpertContext`** contains only what the expert needs:
- `relevant_memories: list[Memory]` — curated by the orchestrator
- `conversation_summary: str` — what has happened so far this session

Experts never access the full memory store or conversation history directly. They are stateless and receive only curated context per call.

### 5.1 Expert Implementations

All experts use **direct Python SDK/API calls** — no CLI wrappers, no MCP servers. The SDK client is constructor-injected, enabling clean test substitution without mocks that can diverge from production behaviour.

| Expert | SDK / Client | Key Tools |
|--------|-------------|-----------|
| `GmailExpert` | `google-api-python-client` | `search_emails`, `read_email`, `send_draft` |
| `CalendarExpert` | `google-api-python-client` | `list_events`, `create_event`, `find_free_time` |
| `JobSearchExpert` | `httpx` + Indeed API | `search_jobs`, `get_job_details` |

Google OAuth2 tokens are stored in Postgres and refreshed automatically. No credentials live in environment variables at runtime — only the client ID/secret needed for the initial OAuth flow.

---

## 6. Memory Model

**File:** `felix/infrastructure/memory.py`

### 6.1 Database Schema

```sql
-- One row per logical conversation (session)
conversations (
  id          UUID PRIMARY KEY,
  session_id  TEXT UNIQUE NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
)

-- Every message exchanged, including tool calls and results
messages (
  id               UUID PRIMARY KEY,
  conversation_id  UUID REFERENCES conversations(id),
  role             TEXT NOT NULL,  -- 'user' | 'assistant' | 'tool'
  content          JSONB NOT NULL,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
)

-- Long-term semantic facts Felix has learned about the user
memories (
  id                      UUID PRIMARY KEY,
  content                 TEXT NOT NULL,
  tags                    TEXT[] NOT NULL DEFAULT '{}',
  source_conversation_id  UUID REFERENCES conversations(id),
  search_vector           TSVECTOR GENERATED ALWAYS AS (to_tsvector('english', content)) STORED,
  created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
)

CREATE INDEX memories_search_idx ON memories USING GIN(search_vector);
```

### 6.2 Memory Extraction

After each interaction, Felix makes a focused Claude call:

> *"Given this conversation, extract any facts about the user, their preferences, or their situation that are worth remembering long-term. Return only new or updated facts as a JSON list. If nothing is worth remembering, return an empty list."*

Results are upserted into the `memories` table. This keeps the memory store intentionally curated rather than a raw transcript dump.

### 6.3 Memory Retrieval

Before each request, the orchestrator queries for relevant memories using Postgres full-text search:

```sql
SELECT content, tags FROM memories
WHERE search_vector @@ plainto_tsquery('english', :query)
ORDER BY ts_rank(search_vector, plainto_tsquery('english', :query)) DESC
LIMIT 10;
```

Full-text search is sufficient for a single-user system with hundreds to low thousands of memories. pgvector/embeddings can be layered in later without schema changes.

---

## 7. API & Pipeline Abstraction

### 7.1 Pipeline Interfaces

**File:** `felix/domain/ports.py`

```python
class InputPipeline(Protocol):
    async def receive(self) -> Message: ...

class OutputPipeline(Protocol):
    async def send(self, response: Response) -> None: ...
```

### 7.2 Phase 1 — HTTP Pipeline

**File:** `felix/infrastructure/pipelines/http.py`

```
POST   /api/v1/chat              Send a message to Felix
GET    /api/v1/health            Liveness check
GET    /api/v1/memories          List stored memories (debugging/introspection)
DELETE /api/v1/memories/{id}     Remove a specific memory
```

Request/response are plain JSON. Session continuity is maintained via `session_id` in the request body.

### 7.3 Phase 2 — Voice Pipeline (Raspberry Pi)

When the Pi is available, the voice layer plugs in as two new implementations of the pipeline interfaces:

- **`VoiceInputPipeline`**: WebSocket stream from `felix-pi` (Go edge service) → receives audio chunks → STT → emits `Message`
- **`VoiceOutputPipeline`**: receives `Response` → TTS (Coqui for self-hosted, AWS Polly for cloud) → streams audio back to Pi

The Go `felix-pi` service handles hardware: microphone capture, Porcupine wake-word detection, speaker output. It communicates with the Python backend exclusively via WebSocket.

**The `FelixOrchestrator` does not change between Phase 1 and Phase 2.**

---

## 8. Infrastructure & Configuration

### 8.1 Services

| Service | Purpose | Local Config |
|---------|---------|-------------|
| PostgreSQL | Conversation history, memories, OAuth tokens | `postgresql://felix:felix@localhost:5432/felix` |
| Redis | Session caching, future task queue | `redis://localhost:6379` |

### 8.2 Deployment Tiers

Controlled by `FELIX_DEPLOYMENT_TIER` env var:

| Tier | TTS | Voice | Use Case |
|------|-----|-------|---------|
| `self_hosted` | Coqui (local) | Porcupine + local STT | Pi with no cloud dependency |
| `hybrid` | Either | Pi for I/O, cloud backend | Pi + home server |
| `cloud` | AWS Polly | WebSocket to Pi | Full cloud backend |

Phase 1 (this spec) is tier-agnostic — no TTS or voice yet.

### 8.3 Dependency Management

`pyproject.toml` with `uv` for fast, reproducible installs.

Core dependencies:
- `fastapi`, `uvicorn` — API server
- `anthropic` — Claude SDK
- `sqlalchemy`, `alembic` — ORM and migrations
- `google-api-python-client`, `google-auth-oauthlib` — Google integrations
- `httpx` — async HTTP client (Indeed and other REST APIs)
- `redis` — cache and session store
- `pydantic-settings` — typed configuration from environment

Dev dependencies:
- `pytest`, `pytest-asyncio`, `pytest-cov`
- `ruff`, `mypy` (strict mode)
- `pre-commit`

---

## 9. Testing Strategy

### 9.1 Philosophy

- Tests written **before** implementation (TDD)
- Integration tests hit **real APIs** with dedicated test credentials — no mocks that can diverge from production behaviour
- Fast local iteration: `pytest -m unit` runs in seconds; full suite in CI: `pytest -m "unit or integration"`

### 9.2 Test Layers

**Unit tests** (`tests/unit/`) — zero I/O, fast:
- `domain/` — model validation, error types, `ToolDefinition` schema correctness
- `application/` — full orchestrator agentic loop exercised with:
  - `StubLLMClient` — returns scripted response sequences (tool call → tool result → final text)
  - `InMemoryMemoryStore` — plain dict implementation
  - `StubExpert` — echoes args as result

**Integration tests** (`tests/integration/`) — real network, real database:
- `experts/` — each expert tested against live APIs (Gmail, Calendar, Indeed) using dedicated test credentials
- `api/` — full stack: HTTP request → orchestrator → experts → response, with real Postgres + Redis via Docker Compose

### 9.3 Coverage Targets

| Layer | Target |
|-------|--------|
| `domain/` | 100% |
| `application/` | 95%+ |
| `infrastructure/` | 80%+ (happy path + key error paths per expert) |

### 9.4 CI Enforcement

- `ruff check` — linting
- `mypy --strict` — type checking (zero errors required)
- `pytest --cov --cov-fail-under=90` — coverage gate
- All enforced via pre-commit hooks and GitHub Actions

---

## 10. Implementation Phases

| Phase | Description | Commit message |
|-------|-------------|----------------|
| 0 | Repo bootstrap: spec, pyproject.toml, docker-compose, pre-commit | `chore: bootstrap repo` |
| 1 | Domain layer: models, ports, errors | `feat: domain layer` |
| 2 | Application layer: orchestrator, registry, session | `feat: application layer` |
| 3 | Infrastructure: Postgres memory store + migrations | `feat: postgres memory store` |
| 4 | Infrastructure: Claude client | `feat: claude client` |
| 5 | Infrastructure: Gmail, Calendar, JobSearch experts | `feat: expert modules` |
| 6 | API layer: FastAPI app + HTTP pipeline + DI wiring | `feat: api layer` |
| 7 | Hardening: types, coverage gate, README, local dev docs | `chore: hardening` |

---

## 11. Out of Scope for Phase 1

The following will each get their own specs:

- Voice pipeline (Porcupine, STT, TTS, WebSocket) — pending Raspberry Pi hardware
- Proactive/scheduled agent actions (cron, Redis task queue)
- Notion expert module
- Web UI or mobile client
- Multi-user support
- pgvector/semantic similarity search for memory retrieval
