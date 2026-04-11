# CLAUDE.md

This file provides guidance to Claude Code when working with Felix.

## Project Overview

**Felix** is a voice-first personal assistant platform. The system runs on consumer hardware (prototype: Raspberry Pi 5, production: purpose-built device with NPU compute). Both the Python backend and Go edge service run on the same device, communicating locally over WebSocket.

**Key design decisions:**
- Voice-first: wake word → capture → orchestration → inference → TTS playback
- Expert system: dynamically assembled specialist agents from blueprints
- Lenses: always-on personality filters (prompt injection)
- Privacy-first: all processing on-device by default
- Provider abstraction: seamless switching between Ollama (local), network, and cloud compute

**Repository structure:**
- `felix/` monorepo (was `felix-backend`, renamed to reflect both Python + Go)
- `backend/` — Python platform runtime
- `edge/` — Go edge service (was separate `felix-pi` repo, now archived)

**Deployment tiers** (set via `FELIX_DEPLOYMENT_TIER`): `self_hosted` | `hybrid` | `cloud`

## Infrastructure Stack

- **Language** — Python 3.12 (Anthropic SDK, Whisper, document parsing)
- **API** — FastAPI + WebSocket (async-first, low-latency voice)
- **Edge** — Go (single binary, goroutine concurrency for Pi)
- **Database** — PostgreSQL + pgvector (relational + vector search in one engine)
- **Cache/Queue** — Redis + RQ (background jobs, session state)
- **Observability** — OpenTelemetry (structured tracing from day one)
- **Model Inference** — via ModelProvider abstraction
  - Primary: Gemma 4 E2B Q4_0 via Ollama (on-device, ~3.2GB)
  - Alternative: OllamaNetworkProvider (home server)
  - Cloud: FelixCloudProvider (Tier 3, paid)
  - Dev: AnthropicProvider (Anthropic API directly)
- **STT** — Whisper (local, high accuracy)
- **TTS** — Coqui (local) or Polly (cloud)

**Local dev services:**
- PostgreSQL at `postgresql://felix:felix@localhost:5432/felix`
- Redis at `redis://localhost:6379`

## Environment Setup

Copy `.env.example` to `.env` and fill in the required keys:

- `ANTHROPIC_API_KEY` — Claude API (dev/power users only; default is Gemma 4 via Ollama)
- `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` / `GOOGLE_REDIRECT_URI` — Gmail and Calendar OAuth
- `INDEED_API_KEY` — Job search integration
- `DATABASE_URL` — Postgres connection
- `REDIS_URL` — Redis connection
- `PORCUPINE_ACCESS_KEY` — wake-word detection (Picovoice)
- `COQUI_MODEL_PATH` — local TTS model path (self-hosted tier only)
- `AWS_*` — cloud TTS via Polly (cloud tier only)

## Key Modules

- `backend/api/` — FastAPI gateway + WebSocket handler
- `backend/orchestrator/` — Core orchestrator + embedding routing
- `backend/experts/` — Expert system (blueprints, instantiation, lifecycle)
- `backend/lenses/` — Lenses (ADHD, Humanizer, custom)
- `backend/blueprints/` — Official blueprint YAML files
- `backend/integrations/` — Gmail, Calendar, Indeed API clients
- `backend/providers/` — ModelProvider, STT, TTS, Storage, Queue, Secrets abstractions
- `backend/memory/` — User profile + semantic memory retrieval
- `backend/data/` — SQLAlchemy models
- `edge/` — Go edge service (wake word, audio capture, playback)

## Design Principles

1. **Provider Abstraction** — All external dependencies are abstract interfaces. Swap Ollama for Anthropic, Coqui for Polly, without code changes.
2. **Stateless Inference** — Models receive full context each call. Conversation history and state live in Postgres/pgvector.
3. **Privacy-First** — On-device is the default. Cloud is opt-in. Provider abstraction ensures no vendor lock-in.
4. **Composable Experts** — Blueprints are declarative YAML. Integration code is shared. Add Experts without touching the orchestrator.
5. **Always-On Lenses** — Personality and preferences injected into every prompt via LensManager.

## Testing

- `tests/unit/` — Fast, zero I/O tests (stubs for orchestrator, memory, Experts)
- `tests/integration/` — Real APIs, real database (Postgres + Redis via Docker)
- Run unit tests: `uv run pytest -m unit`
- Run all tests: `uv run pytest`
- Coverage gate: `pytest --cov=backend --cov-fail-under=90`
