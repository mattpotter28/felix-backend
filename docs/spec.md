# Felix Platform Specification

**Version:** 0.3 (Full Platform Design)
**Status:** Architecture Approved, Scaffold Phase
**Last Updated:** April 11, 2026

---

## 1. Overview

Felix is a **voice-first personal assistant platform** that runs on consumer hardware (prototype: Raspberry Pi 5, production: purpose-built device with dedicated NPU compute). The system has two primary layers:

- **Edge Service (Go)** — Runs on the Felix device. Handles wake word detection, audio capture, WebSocket streaming, and TTS playback.
- **Platform Backend (Python)** — Runs on the same device (or optionally offloaded). Handles STT, orchestration, Expert instantiation, Lens application, and model inference via the ModelProvider abstraction.

Both services communicate locally over WebSocket. Cloud is an optional paid tier, never a requirement.

---

## 2. Core Concepts

### Expert System

**Experts** are dynamically assembled specialist agents, created on-demand from blueprints. When a user expresses a domain need ("help me with job hunting"), Felix:

1. Matches intent to a blueprint via embedding similarity (no Claude call needed for routing)
2. Loads the blueprint YAML (declares required context fields, required integrations, system prompt template)
3. Pulls required user context fields from the user profile
4. Hydrates the system prompt template with that context
5. Wires up the required integration clients (Gmail, Indeed, etc.)
6. Creates a live Expert instance — a personalized agent unique to that user

Two users instantiating the same Job Hunt blueprint get meaningfully different Experts based on their location, profession, experience level, and saved documents.

**Expert lifecycle:**
- `Instantiate` — "Felix, help me find a job"
- `Active` — Expert available for voice or app chat
- `Suspend` — "Pause the job hunt expert" (context preserved, not consuming resources)
- `Resume` — "Resume the job hunt expert" (context restored from memory)
- `Kill` — "I don't need this anymore" (context archived or purged)

Multiple Experts can be active simultaneously. Felix routes intents to the appropriate one based on embedding similarity.

**Blueprints** are YAML files that define an Expert. They live in `backend/blueprints/` and are open source. Structure:

```yaml
metadata:
  id: job_hunt
  name: Job Hunt
  version: 1.0.0
  description: Helps you find, evaluate, and apply for jobs

required_context:
  - user.profession
  - user.location
  - user.experience_level
  - documents.resume

required_integrations:
  - gmail
  - indeed

system_prompt_template: |
  You are a job search specialist helping {{user.name}}, a {{user.experience_level}}
  {{user.profession}} based in {{user.location}}. Your goal is to help them find
  relevant roles, evaluate fit, track applications, and prepare for interviews.
  {{#if documents.resume}}
  Their current resume is available for reference.
  {{/if}}

tools:
  - search_jobs
  - summarize_email_thread
  - compare_jd_to_resume
  - track_application
  - suggest_followup

lifecycle_hooks:
  on_suspend: save_active_applications
  on_resume: surface_pending_followups
  on_kill: archive_application_history
```

**Expert memory** is persistent but external to the model (models are stateless between calls):
- **Structured state** — stored in Postgres (applications tracked, follow-up dates, company preferences)
- **Semantic memory** — conversation summaries embedded and stored in pgvector, retrieved via similarity search on resume
- Lifecycle hooks manage this: `on_suspend` saves state, `on_resume` retrieves and injects into the context window

**Proactive suggestions** — Felix monitors conversation patterns via embedding similarity. When recent conversation consistently matches an uninstantiated blueprint, Felix surfaces: *"It sounds like you've been job hunting. Want me to set up a Job Hunt Expert?"*

### Lenses

**Lenses** are always-on personal filters that shape how Felix interacts with the user — not activated on demand, they run on every response. Examples:
- **ADHD Lens** — "Present information in short bullets. Maximum 3 priorities. Never use long paragraphs."
- **Humanizer Lens** — "Avoid corporate jargon. Use conversational, natural language."

Lenses are implemented as **prompt injection**: a `LensManager` assembles the instructions of all active Lenses and prepends them to every system prompt before inference. No separate processing step, no post-processing pipeline — just a richer system prompt.

```python
# Every inference call:
system_prompt = lens_manager.inject(base_system_prompt, active_lenses)
response = model.complete(messages, system_prompt)
```

### User Context

Felix maintains a structured user profile:
- **Explicit fields** — filled during onboarding or via the companion app (name, profession, location, experience level)
- **Inferred fields** — Felix proposes additions from conversation ("You mentioned you're targeting senior roles in Austin"). User confirms or rejects. Only confirmed additions are persisted.

Stored in Postgres as `UserProfile`. Documents (resume, references, etc.) come separately through the ingestion pipeline and are stored in pgvector with metadata linking to Expert owners.

---

## 3. Request Flow

```
User speaks to Felix device
  ↓
Wake word detected (Porcupine on-device)
  ↓
Audio captured and streamed via WebSocket to Python backend
  ↓
STT (Whisper) transcribes audio → text
  ↓
Embedding similarity routes text to active Expert (or Felix directly)
  ↓
LensManager assembles active Lens instructions
  ↓
Expert receives:
  - User message
  - System prompt (with Lens instructions + user context hydrated)
  - Conversation history retrieved from pgvector
  - Structured state retrieved from Postgres
  ↓
Expert runs inference (Gemma 4 or configured model via ModelProvider)
  ↓
Expert generates response
  ↓
Lifecycle hooks run (if on_suspend/on_resume triggered):
  - Save structured state to Postgres
  - Embed conversation summary to pgvector
  ↓
TTS generates audio from response text
  ↓
Audio streamed back to device via WebSocket
  ↓
Device plays audio
  ↓
Any side effects emitted as structured actions in WebSocket response:
  - expert_instantiated, expert_suspended, expert_killed
  - email_drafted, calendar_event_created
  - document_ingested, memory_updated
```

---

## 4. Compute Tiers

Felix supports three compute tiers. The tier is determined by user configuration and task complexity:

| Tier | Provider | Where | Model | Use Case |
|------|----------|-------|-------|----------|
| 1 — On-device | `OllamaLocalProvider` | Felix device | Gemma 4 E2B Q4_0 (~3.2GB RAM, prototype) | All processing stays on device, fully private |
| 2 — Local network offload | `OllamaNetworkProvider` | Home server / PC on local network | Larger Gemma 4 | Privacy maintained, higher capability |
| 3 — Felix Cloud | `FelixCloudProvider` | Felix-hosted servers | High-quality model | Paid subscription, managed service |

**Developer option** — `AnthropicProvider` — routes requests directly to Anthropic API. Used for development and power users who want maximum capability.

The `ModelProvider` abstraction allows seamless switching between tiers without changing application code.

---

## 5. Compute Stack

| Layer | Technology | Justification |
|-------|-----------|---------------|
| Language | Python 3.12 | Anthropic SDK, Whisper, document parsing all mature in Python ecosystem |
| API Framework | FastAPI + WebSocket | Async-first, auto-OpenAPI docs, native WebSocket support, low-latency voice pipeline |
| Edge Service | Go | Single compiled binary, goroutine concurrency ideal for Pi, minimal overhead on constrained hardware |
| Database | PostgreSQL + pgvector | Relational state + vector search in one engine, no separate vector DB for prototype |
| Cache/Queue | Redis | Ephemeral session state, RQ for background tasks (ingestion, lifecycle events) |
| Observability | OpenTelemetry | Structured tracing from day one, provider-agnostic log sink |
| Model Inference | Via ModelProvider abstraction | Ollama for local (Tier 1/2), Anthropic API for dev, Felix Cloud for Tier 3 |
| STT | Whisper (OpenAI) | High accuracy, runs locally, no external dependency if offline after initial setup |
| TTS | Coqui (local) or Polly (cloud) | Coqui for Tier 1/2, AWS Polly for Tier 3 |

---

## 6. Directory Structure

```
felix/
├── backend/                        # Python platform runtime
│   ├── api/
│   │   ├── gateway.py              # FastAPI app + WebSocket handler
│   │   └── auth.py                 # JWT auth for device sessions
│   ├── orchestrator/
│   │   ├── felix.py                # Core orchestrator + daily briefing
│   │   └── router.py               # Embedding-based Expert routing
│   ├── experts/
│   │   ├── base.py                 # Abstract Expert class
│   │   ├── registry.py             # Load + validate blueprints
│   │   ├── instantiator.py         # Blueprint + user context → Expert instance
│   │   └── lifecycle.py            # Suspend / resume / kill + memory hooks
│   ├── lenses/
│   │   ├── base.py                 # Abstract Lens class
│   │   ├── manager.py              # Assembles + injects active Lens instructions
│   │   ├── adhd.py
│   │   └── humanizer.py
│   ├── blueprints/                 # Official blueprint YAML files (open source)
│   │   ├── job_hunt.yaml
│   │   ├── fitness.yaml
│   │   └── nutrition.yaml
│   ├── ingestion/
│   │   ├── watcher.py              # Watchdog — monitors ~/felix/inbox/
│   │   ├── extractor.py            # PDF, docx, txt → plain text
│   │   ├── chunker.py
│   │   ├── embedder.py
│   │   └── vector_store.py         # pgvector read/write
│   ├── integrations/               # Tool implementations (wired by instantiator)
│   │   ├── gmail.py
│   │   ├── gcal.py
│   │   └── indeed.py
│   ├── providers/
│   │   ├── model/
│   │   │   ├── base.py             # ModelProvider interface
│   │   │   ├── ollama_local.py     # Tier 1 — on-device
│   │   │   ├── ollama_network.py   # Tier 2 — local network
│   │   │   ├── felix_cloud.py      # Tier 3 — cloud
│   │   │   └── anthropic.py        # Dev / power user
│   │   ├── stt/
│   │   │   ├── base.py
│   │   │   └── whisper.py
│   │   ├── tts/
│   │   │   ├── base.py
│   │   │   ├── coqui.py
│   │   │   └── polly.py
│   │   ├── storage/
│   │   ├── queue/
│   │   └── secrets/
│   ├── memory/
│   │   ├── user_profile.py         # Structured user context
│   │   └── expert_memory.py        # Semantic memory retrieval from pgvector
│   ├── data/
│   │   ├── db.py
│   │   └── models.py               # SQLAlchemy models
│   ├── observability/
│   │   ├── tracing.py
│   │   └── logging.py
│   └── config.py
├── edge/                           # Go edge service
│   ├── main.go
│   ├── wake/                       # Porcupine wake word detection
│   ├── audio/                      # Mic capture + WebSocket streaming
│   └── playback/                   # TTS audio output
├── docs/
│   ├── context.md                  # Product vision
│   └── spec.md                     # This file
├── tests/
│   ├── unit/
│   └── integration/
├── pyproject.toml
├── docker-compose.yml              # Postgres + Redis (dev)
├── Dockerfile
├── CLAUDE.md
└── README.md
```

---

## 7. Data Model

### UserProfile (Postgres)
```sql
users (
  id UUID PRIMARY KEY,
  name TEXT,
  profession TEXT,
  location TEXT,
  experience_level TEXT,
  active_experts JSON,      -- list of Expert instance IDs
  active_lenses JSON,       -- list of Lens names
  created_at TIMESTAMP,
  updated_at TIMESTAMP
)
```

### Expert Instance (Postgres)
```sql
expert_instances (
  id UUID PRIMARY KEY,
  user_id UUID REFERENCES users,
  blueprint_id TEXT,        -- job_hunt, fitness, etc.
  status TEXT,              -- active, suspended, killed
  instantiated_at TIMESTAMP,
  last_interaction TIMESTAMP,
  metadata JSON             -- blueprint-specific state
)
```

### Conversation History (pgvector)
```sql
expert_memories (
  id UUID PRIMARY KEY,
  expert_instance_id UUID REFERENCES expert_instances,
  summary TEXT,             -- conversation summary
  embedding vector(1536),   -- embedded summary
  created_at TIMESTAMP
)
```

### Documents (pgvector)
```sql
documents (
  id UUID PRIMARY KEY,
  user_id UUID REFERENCES users,
  expert_owner TEXT,        -- job_hunt, fitness, etc. or NULL
  filename TEXT,
  content TEXT,
  embedding vector(1536),   -- for RAG retrieval
  chunk_index INT,
  ingested_at TIMESTAMP
)
```

---

## 8. WebSocket Protocol

**Client → Server (audio in, metadata):**
```json
{
  "session_id": "user_abc123",
  "audio_chunk": "<base64 binary>",
  "is_final": false,
  "timestamp": 1711234567
}
```

**Server → Client (text + audio out + actions):**
```json
{
  "response_text": "You have 3 unread emails and a meeting at 2pm...",
  "audio_stream": "<base64 TTS audio>",
  "expert_activated": "job_hunt",
  "compute_tier_used": 1,
  "actions": [
    {"type": "email_flagged", "id": "msg_xyz"},
    {"type": "expert_instantiated", "blueprint": "job_hunt"},
    {"type": "document_ingested", "filename": "resume_v2.pdf", "expert": "job_hunt"},
    {"type": "memory_updated", "expert": "job_hunt", "key": "applications_tracked"}
  ]
}
```

---

## 9. Provider Abstraction Interfaces

All infrastructure dependencies are abstracted. This is what makes Felix deployment-agnostic.

**ModelProvider**
```python
class ModelProvider(ABC):
    tier: ComputeTier

    async def complete(self, messages: list[Message], system: str) -> str:
        """Run inference."""

    async def embed(self, text: str) -> list[float]:
        """Generate embedding for semantic search."""

    async def health_check(self) -> bool:
        """Is the provider healthy?"""
```

**STTProvider**
```python
class STTProvider(ABC):
    async def transcribe(self, audio_bytes: bytes) -> str:
        """Audio → text."""

    async def health_check(self) -> bool: ...
```

**TTSProvider**
```python
class TTSProvider(ABC):
    async def synthesize(self, text: str) -> bytes:
        """Text → audio."""

    async def health_check(self) -> bool: ...
```

All other providers (StorageProvider, QueueProvider, SecretsProvider) follow the same pattern. This allows seamless swapping between local, network, and cloud implementations without touching business logic.

---

## 10. Demo Scope (Anthropic Demo)

**What we build for the demo:**

| Component | Status |
|-----------|--------|
| Backend API | FastAPI running, WebSocket handler working |
| Orchestrator | Routes text to Experts or Felix directly |
| Expert system | Blueprints load, instantiate with user context, suspend/resume/kill |
| Expert memory | pgvector retrieval on resume, structured state in Postgres |
| Routing | Embedding similarity, no Claude call needed |
| Lenses | LensManager injects into every prompt |
| User context | Profile in Postgres, explicit + inferred fields |
| Proactive suggestions | Background job surfaces recommendations |
| Document ingestion | Drop folder watcher, embedding → pgvector |
| 2–3 official blueprints | Job Hunt (required), Fitness or Nutrition (optional) |
| Integrations | Gmail, Google Calendar, Indeed |
| ModelProvider | Anthropic for dev, OllamaLocalProvider wired + tested |
| Edge service (Go) | Wake word → capture → WebSocket → TTS playback |

**Out of scope:**
- Felix Cloud (Tier 3) infrastructure
- Companion app (iOS/Android/macOS/Windows)
- Multi-user / multi-device support
- Community blueprint import
- Production hardware spec

---

## 11. Design Principles

- **Privacy-first** — On-device is the default. Cloud is opt-in. No personal data in logs.
- **Stateless inference** — Models are stateless between calls. Memory is external (Postgres + pgvector). Lifecycle hooks manage persistence.
- **Provider abstraction** — No vendor lock-in. Every external dependency is abstracted.
- **Composable Experts** — Blueprints are YAML declarations. Integration code is shared. Users get personalized Experts by hydrating blueprints with their context.
- **Always-on Lenses** — Personality and cognitive preferences are injected, not bolted on.
- **Extensible** — Add new blueprints and integrations without touching the core orchestrator.

---

## 12. Next Steps

1. **Phase 0 (current)** — Complete scaffold: pyproject.toml, docker-compose.yml, backend/ + edge/ directory structure, pre-commit hooks.
2. **Phase 1** — Domain layer (models, interfaces) and data layer (Postgres + pgvector setup).
3. **Phase 2** — Application layer (orchestrator, Expert instantiation, routing, lifecycle).
4. **Phase 3** — API layer (FastAPI gateway, WebSocket handler).
5. **Phase 4** — Integration layer (Gmail, Calendar, Indeed clients).
6. **Phase 5** — Lenses system and memory retrieval.
7. **Phase 6** — Edge service (Go) and WebSocket protocol implementation.
8. **Phase 7** — Testing, hardening, documentation.
