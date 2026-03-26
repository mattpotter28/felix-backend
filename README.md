# Felix Backend

Felix is an AI-powered personal assistant. This repository contains the Python backend — the reasoning engine that powers Felix's intelligence, memory, and integrations.

## What Felix Does

Felix is an **autonomous agent** built on Claude AI. It connects to your external services (Gmail, Google Calendar, job search) through modular expert components, maintains long-term memory of facts and preferences, and responds to requests via a clean HTTP API.

The system is designed in two phases:

- **Phase 1 (this repo):** The backend brain — API, agent loop, memory, and expert integrations. No hardware required.
- **Phase 2:** Voice I/O via a Raspberry Pi edge service (`felix-pi`). The voice layer plugs in without changing the core.

## Architecture

Felix uses **Clean Architecture** with three layers that have strict dependency rules:

```
API Layer          →  FastAPI routes, dependency injection wiring
Application Layer  →  FelixOrchestrator, ExpertRegistry, AgentSession
Domain Layer       →  Models and interfaces (no I/O, no external deps)
Infrastructure     →  Claude SDK, Postgres, Google APIs, Indeed, HTTP pipeline
```

The key design patterns:

- **Orchestrator + Specialists:** Felix (the orchestrator) holds full context and memory. Expert modules (Gmail, Calendar, job search) receive only the curated context they need for each task — they are stateless and isolated.
- **Pipeline abstraction:** Input/output is defined as swappable interfaces. Phase 1 uses HTTP. Phase 2 will swap in a voice pipeline (WebSocket + STT/TTS) without touching the agent.
- **Injected dependencies:** Every infrastructure dependency (Claude client, DB, expert SDK clients) is injected via constructor. Nothing is imported directly by business logic. This makes testing clean and reliable.

For the full design rationale, data model, API spec, and implementation plan, see [`docs/spec.md`](docs/spec.md).

## Project Structure

```
felix/
├── domain/          # Pure Python — models, interfaces, errors. No I/O.
├── application/     # Agent loop, expert registry, session management
├── infrastructure/  # Claude, Postgres, Google APIs, Indeed, HTTP pipeline
└── api/             # FastAPI app, routes, DI wiring

tests/
├── unit/            # Fast, zero I/O — orchestrator tested with stubs
└── integration/     # Real APIs, real database
```

## Local Development

### Prerequisites

- Python 3.12+
- [uv](https://docs.astral.sh/uv/) for dependency management
- Docker and Docker Compose

### Setup

```bash
cp .env.example .env
# Fill in required API keys in .env

docker compose up -d          # Start Postgres and Redis
uv sync                       # Install dependencies
uv run alembic upgrade head   # Run migrations
uv run uvicorn felix.api.app:app --reload
```

Felix is now running at `http://localhost:8000`.

```bash
curl -X POST http://localhost:8000/api/v1/chat \
  -H "Content-Type: application/json" \
  -d '{"message": "What do I have on my calendar tomorrow?", "session_id": "dev-1"}'
```

### Running Tests

```bash
uv run pytest -m unit            # Fast unit tests (no network)
uv run pytest -m integration     # Integration tests (requires real API credentials)
uv run pytest --cov              # Full suite with coverage report
```

## Environment Variables

See `.env.example` for all required variables. Key ones:

| Variable | Purpose |
|----------|---------|
| `ANTHROPIC_API_KEY` | Claude AI |
| `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` | Gmail and Calendar OAuth |
| `GOOGLE_REDIRECT_URI` | OAuth callback URL |
| `INDEED_API_KEY` | Job search |
| `FELIX_DEPLOYMENT_TIER` | `self_hosted` \| `hybrid` \| `cloud` |
| `DATABASE_URL` | Postgres connection string |
| `REDIS_URL` | Redis connection string |

## Expert Modules

Each expert implements a single `ExpertModule` interface and is registered at startup. Claude decides which tools to call; the expert executes them.

| Expert | Integration | Tools |
|--------|------------|-------|
| `GmailExpert` | Google Gmail API | `search_emails`, `read_email`, `send_draft` |
| `CalendarExpert` | Google Calendar API | `list_events`, `create_event`, `find_free_time` |
| `JobSearchExpert` | Indeed API | `search_jobs`, `get_job_details` |

To add a new expert: implement `ExpertModule`, register it in `api/dependencies.py`. Nothing else changes.

## What's Not in Phase 1

The following will each get their own specs and implementation phases:

- Voice pipeline (wake-word, STT, TTS, WebSocket) — pending Raspberry Pi
- Proactive/scheduled actions
- Notion integration
- Web or mobile UI
- Multi-user support
