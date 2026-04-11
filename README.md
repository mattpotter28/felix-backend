# Felix — Voice-First Personal Assistant Platform

Felix is a **voice-first personal assistant platform** designed to run on consumer hardware (prototype: Raspberry Pi 5, production: purpose-built device). The system consists of two services running on the same device, communicating locally over WebSocket.

**Status:** Architecture Approved · Scaffold Phase · Ready for Implementation

---

## What Felix Does

Felix is a conversational AI assistant that:
- **Listens** via on-device wake word detection (Porcupine)
- **Routes** user intents to dynamically instantiated Expert agents via embedding similarity
- **Personalizes** every response with active Lenses (always-on personal filters)
- **Remembers** both structured state and semantic context across sessions
- **Ingests** documents (resume, references, notes) and makes them available to relevant Experts
- **Works offline** — all processing happens on-device by default. Cloud is optional, never required.

---

## Architecture at a Glance

```
┌─────────────────────────────────────────────────────────┐
│                   Felix Device (Pi)                     │
│                                                         │
│  ┌─ Go Edge Service ──────────────────────────────┐   │
│  │ Wake word detection → audio capture → WebSocket │   │
│  └─────────────────────────┬──────────────────────┘   │
│                            ↕ WebSocket                 │
│  ┌─ Python Backend ────────────────────────────────┐   │
│  │ STT → Orchestrator → Expert routing → Inference │   │
│  │ (Lenses, memory retrieval, persistence)        │   │
│  └──────────────────────────────────────────────────┘   │
│                                                         │
│  PostgreSQL + Redis (local)                            │
└─────────────────────────────────────────────────────────┘

     Optional (Paid)
         ↓
   Felix Cloud (Tier 3)
```

---

## Key Concepts

**Experts** — Specialist agents assembled on-demand from blueprints. A blueprint declares required context fields, integrations, and a system prompt template. When a user asks for help with job hunting, Felix loads the Job Hunt blueprint, hydrates it with that user's location/profession/experience, and creates a personalized Expert instance. Two users get meaningfully different Experts.

**Lenses** — Always-on personality filters (e.g., ADHD Lens: "present in short bullets"). Implemented as prompt injection: the system prompt is enriched with Lens instructions before every inference call.

**Memory** — Persistent but external to the model (models are stateless). Structured state lives in Postgres; semantic memories (conversation summaries) live in pgvector. Lifecycle hooks manage persistence on suspend/resume.

**Routing** — User messages are embedded and compared against active Expert descriptions. Highest similarity above threshold routes to that Expert. No Claude call needed for routing — embedding similarity is enough.

---

## Directory Structure

```
felix/
├── backend/                    # Python platform runtime
│   ├── api/
│   │   ├── gateway.py          # FastAPI app + WebSocket handler
│   │   └── auth.py             # JWT auth for device sessions
│   ├── orchestrator/
│   │   ├── felix.py            # Core orchestrator + daily briefing
│   │   └── router.py           # Embedding-based Expert routing
│   ├── experts/
│   │   ├── base.py
│   │   ├── registry.py
│   │   ├── instantiator.py     # Blueprint + context → Expert instance
│   │   └── lifecycle.py        # Suspend/resume/kill + memory hooks
│   ├── lenses/
│   │   ├── base.py
│   │   ├── manager.py          # Assembles + injects active Lens instructions
│   │   ├── adhd.py
│   │   └── humanizer.py
│   ├── blueprints/             # Official blueprints (open source YAML)
│   │   ├── job_hunt.yaml
│   │   ├── fitness.yaml
│   │   └── nutrition.yaml
│   ├── ingestion/              # Document processing pipeline
│   ├── integrations/           # Gmail, Calendar, Indeed API clients
│   ├── providers/              # ModelProvider, STT, TTS, Storage, Queue, Secrets
│   ├── memory/                 # User profile + semantic memory retrieval
│   ├── data/                   # SQLAlchemy models
│   └── observability/          # OpenTelemetry tracing + logging
│
├── edge/                       # Go edge service (Raspberry Pi)
│   ├── main.go
│   ├── wake/                   # Porcupine wake word detection
│   ├── audio/                  # Mic capture + WebSocket streaming
│   └── playback/               # TTS audio playback
│
├── docs/
│   ├── spec.md                 # Full technical specification
│   └── context.md              # Product vision document
├── tests/
│   ├── unit/                   # Fast, zero I/O tests
│   └── integration/            # Real APIs + database
├── pyproject.toml
├── docker-compose.yml          # Postgres + Redis (dev)
├── Dockerfile
├── CLAUDE.md                   # Project instructions
└── .env.example                # All required env vars
```

---

## Local Development

### Prerequisites

- Python 3.12+
- [uv](https://docs.astral.sh/uv/) for dependency management
- Docker and Docker Compose
- Go 1.20+ (for edge service development)

### Setup

```bash
# Copy environment variables template
cp .env.example .env
# Fill in ANTHROPIC_API_KEY and other required vars

# Start Postgres + Redis
docker compose up -d

# Install Python dependencies
uv sync

# Run migrations
uv run alembic upgrade head

# Start the backend
uv run uvicorn backend.api.gateway:app --reload
```

The backend will be available at `http://localhost:8000`.

### WebSocket Testing

```bash
# Use wscat or similar to test WebSocket
npm install -g wscat
wscat -c ws://localhost:8000/ws/user_abc123
```

### Running Tests

```bash
# Unit tests only (fast)
uv run pytest -m unit

# Full suite (requires real API credentials for integration tests)
uv run pytest

# Coverage report
uv run pytest --cov=backend --cov-fail-under=90
```

---

## Environment Variables

See `.env.example` for the complete list. Key variables:

| Variable | Purpose |
|----------|---------|
| `ANTHROPIC_API_KEY` | Claude AI (dev/power users only) |
| `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` | Gmail & Calendar OAuth |
| `GOOGLE_REDIRECT_URI` | OAuth callback (e.g., http://localhost:8000/auth/google/callback) |
| `INDEED_API_KEY` | Job search integration |
| `DATABASE_URL` | Postgres connection |
| `REDIS_URL` | Redis connection |
| `FELIX_DEPLOYMENT_TIER` | `self_hosted` \| `hybrid` \| `cloud` |

---

## Compute Tiers

Felix supports three compute tiers. The user can configure which tier to use:

| Tier | Where | Model | Privacy | Cost |
|------|-------|-------|---------|------|
| 1 — On-device | Felix device | Gemma 4 E2B Q4_0 (~3.2GB) | ✓ Full | Free |
| 2 — Local network | Home server / PC | Larger Gemma 4 | ✓ Full | Free |
| 3 — Felix Cloud | Felix-hosted servers | High-quality model | Optional | Paid |

The `ModelProvider` abstraction handles switching between tiers transparently.

---

## Demo Scope (Anthropic Demo)

**In scope:**
- Backend API + WebSocket handler
- Expert system (blueprints, instantiation, lifecycle)
- Expert memory (pgvector + Postgres)
- Embedding-based routing
- Lenses (ADHD + Humanizer)
- User context (explicit + inferred)
- Document ingestion (drop folder watcher)
- 2–3 official blueprints (Job Hunt required)
- Gmail + Calendar + Indeed integrations
- Go edge service (wake → capture → stream → playback)

**Out of scope:**
- Companion app
- Felix Cloud infrastructure
- Multi-user / multi-device
- Community blueprint import
- Production hardware spec

---

## Architecture Highlights

**Provider Abstraction** — Every external dependency (model inference, STT, TTS, storage, queue, secrets) is accessed through abstract interfaces. This enables:
- Swapping Ollama for Anthropic API without code changes
- Using local Coqui TTS or AWS Polly transparently
- Running on-device, on a home server, or in the cloud with the same codebase

**Stateless Inference** — Models receive the full context in each call. Conversation history and state are retrieved from Postgres/pgvector and injected into the prompt. Models are never trained or fine-tuned.

**Privacy-First** — On-device is the default. No data leaves the device unless explicitly configured. Cloud services are abstracted, so swapping providers is trivial.

**Composable Experts** — Blueprints are declarative YAML. Integration code is shared. New Experts and Lenses can be added without touching the orchestrator.

---

## Next Steps

1. **Phase 0 (current)** — Complete scaffold: pyproject.toml, docker-compose.yml, directory structure, pre-commit hooks
2. **Phase 1** — Domain layer + data layer (Postgres + pgvector)
3. **Phase 2** — Application layer (orchestrator, Expert instantiation, routing)
4. **Phase 3** — API layer (FastAPI, WebSocket)
5. **Phase 4** — Integrations (Gmail, Calendar, Indeed)
6. **Phase 5** — Lenses + memory retrieval
7. **Phase 6** — Edge service (Go) + voice pipeline
8. **Phase 7** — Testing, hardening, documentation

See [`docs/spec.md`](docs/spec.md) for the complete technical specification.

---

## Resources

- **Product Vision** — [`docs/context.md`](docs/context.md)
- **Technical Spec** — [`docs/spec.md`](docs/spec.md)
- **Project Instructions** — [`CLAUDE.md`](CLAUDE.md)
