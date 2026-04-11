Felix — system context document
v0.3 · Voice-first personal assistant platform · For use with Claude Code

1. Product vision
Felix is a consumer hardware product — a purpose-built voice-first personal assistant device sold in stores, designed to sit on a desk or countertop and serve as a natural, conversational interface to an intelligent assistant system.
The end product is not a Raspberry Pi. The Pi is used exclusively as a prototype development platform to prove the concept end-to-end. Production hardware will be purpose-built with dedicated compute (NPU, sufficient RAM, fast local storage) capable of running a capable local model without compromise or perceptible latency.
What Felix is

A hardware device — purpose-built, consumer-grade, designed for mainstream users. Enough on-device compute to run local AI models naturally. Sold in stores like an Amazon Echo or Apple HomePod, but with real intelligence running locally.
A companion app — iOS, Android, macOS, and Windows. Used for configuration, Expert management, direct chat with Felix or individual Experts, and browsing the Expert registry.
An optional cloud tier — Felix Cloud, a paid subscription for users who want server-side processing, higher model quality, or don't want to manage local compute.

What the prototype proves
The Raspberry Pi 5 prototype exists to validate:

Wake word detection → voice capture → intent detection pipeline works end to end
Dynamic Expert instantiation from blueprints works
The companion app communicates with the device correctly
The blueprint registry concept is sound and extensible

Prototype performance limitations are known constraints of the hardware, not design flaws. Production hardware eliminates them.

2. Project overview
Felix is a voice-first personal assistant platform. The goal is a natural, conversational assistant that knows what matters in your life — email, calendar, active goals, personal context — and dynamically assembles domain-specific Experts when you need them, while applying personal Lenses that shape every interaction to fit you specifically.
Privacy is a first-class design constraint. Felix must be fully operable without any data leaving the user's own device. Cloud is an option, never a requirement. All cloud-specific services are abstracted behind provider-agnostic interfaces so the same codebase runs across all deployment modes.
The prototype targets a standard suitable for demonstration to Anthropic. Every architectural decision must be defensible against the SRAD principles: Scalability, Reliability, Availability, and Durability.
Core concepts
Felix (base assistant) — The orchestrator and always-present layer. Scans inbox and calendar, surfaces what matters today, and serves as the single conversational entry point. Routes requests to dynamically instantiated Experts and applies active Lenses before every response.
Experts — Dynamically assembled specialist agents, instantiated on demand from blueprints. When a user expresses a need, Felix assembles a personalized Expert from a blueprint template combined with the user's own context — their resume, location, profession, communication style, ingested documents. Two users instantiating the same blueprint get meaningfully different Experts. Experts are modular, independently lifecycle-managed, and killed when no longer needed.
Lenses — Always-on personal filters that shape how Felix interacts with the user. Not activated on demand — they run on every response. Examples: ADHD Lens, Humanizer Lens. Lenses reflect personality and cognitive style, not domain knowledge.

3. Privacy model
Felix handles sensitive personal data: email, calendar, documents, health and productivity metrics. Privacy is a core architectural property, not a configuration option.

All cloud-specific dependencies (storage, queue, secrets, TTS, model inference) must be abstracted behind provider-agnostic interfaces. Cloud is one deployment target, not a hard dependency. The codebase must pass a "no cloud credentials" test — if all cloud env vars are absent, Felix must still boot and operate fully in local mode.

Privacy principles

Data minimization — Felix only stores what it needs to function. Email and calendar content is not persisted beyond the active session context unless the user explicitly saves a document to the ingestion pipeline.
Local-first default — All processing happens on-device by default. Cloud is opt-in, documented clearly with data residency implications.
No plaintext logging — Email content, calendar events, and document contents must never appear in logs. Structured logs reference IDs and metadata only.
Credential isolation — All secrets managed by the SecretsProvider abstraction — never hardcoded or in plain environment variables in production.
Transparent processing — Felix must be able to explain, on request, what data it currently holds and what it sent to external services in the current session.


4. Compute tiers
Felix supports three compute tiers. The tier used for a given request is determined by task complexity and user configuration. Tiers are not mutually exclusive — Felix routes different tasks to different tiers within the same session.
Tier 1 — On-device
All processing on the Felix device itself. No data leaves the local machine under any circumstances. Uses a locally running model via the ModelProvider abstraction.
Handles: wake word detection, intent routing, daily briefing, task tracking, Lens application, lightweight conversation, simple Expert interactions.
On prototype hardware (Pi 5): Gemma 4 E2B at Q4_0 quantization (~3.2GB RAM). Proves the pipeline but is not representative of production performance.
On production hardware: purpose-built compute running a larger model at natural conversation latency.
Tier 2 — Local network offload
Felix offloads compute-heavy requests to another machine on the user's local network — their PC, home server, or NAS — running a larger model via Ollama or equivalent. Data stays within the home network. Fully private, no Felix servers involved.
Handles: Expert instantiation and reasoning, document RAG, email drafting, complex multi-step tasks.
Configuration: user points Felix at a local network address via the companion app. Felix auto-discovers compatible inference servers via mDNS.
Tier 3 — Felix Cloud (paid)
Felix routes requests to Felix-hosted servers. User pays a subscription. Natural upsell for mainstream users who want capability without managing hardware.
Handles: everything Tier 2 handles, hosted. Higher model quality than most users can run locally.
ModelProvider abstraction
ProviderTierBackendOllamaLocalProvider1Ollama on-deviceOllamaNetworkProvider2Ollama on local network machineFelixCloudProvider3Felix-hosted APIAnthropicProvider3 (dev/power user)Anthropic API directly

5. Expert system
Dynamic instantiation
Experts are not pre-built static modules. They are assembled on demand from blueprints. When a user expresses a domain need, Felix:

Matches the intent to a blueprint in the registry
Pulls relevant user context (profile, resume, location, ingested documents, active Lenses)
Hydrates the blueprint template with that context to produce a personalized system prompt and tool configuration
Instantiates the Expert as an isolated, lifecycle-managed module
Routes subsequent domain requests to that Expert until suspended or killed

Two users instantiating the Job Hunt blueprint get meaningfully different Experts — one tailored to a senior engineer in Austin, another to a junior designer in New York.
Expert lifecycle
Instantiate  →  "Felix, I need help with job hunting"
     ↓
  Active      →  Expert available for conversation via app or voice
     ↓
  Suspend     →  "Pause the job hunt expert" — context preserved, not consuming resources
     ↓
  Resume      →  "Resume the job hunt expert" — context restored
     ↓
   Kill       →  "I don't need this anymore" — context archived or purged
Multiple Experts can be active simultaneously. Felix routes intents to the appropriate one.
Blueprint schema
yamlmetadata:
  id: job_hunt
  name: Job Hunt
  version: 1.0.0
  author: felix-team
  verified: true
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
Expert registry
Official blueprints — maintained by the Felix team. Vetted for quality, tested against the schema, reviewed before publication. Surfaced by default in the companion app with a verified badge. This is the curated pool that grows as Felix expands.
Community blueprints — imported by the user via GitHub URL or blueprint file through the companion app. Felix validates them against the blueprint schema but marks them unverified in the UI. Clear visual distinction from official blueprints at all times.
All blueprint browsing, installation, and management happens through the companion app — not a CLI.

6. Companion app
The companion app is the primary non-voice interface to Felix. It is a consumer-grade app, not a developer tool.
Core screens

Home — active Experts, today's brief summary, pending actions surfaced by Lenses
Chat — direct text conversation with Felix or with a specific active Expert
Experts — browse official registry, manage active Experts, import community blueprints, view Expert conversation history
Lenses — configure active Lenses, review what each Lens is tracking
Settings — compute tier configuration, integrations, device pairing, Felix Cloud subscription

Expert suggestions
When Felix detects a recurring need from conversation context, the app surfaces a suggestion: "It sounds like you might benefit from a Job Hunt Expert. Want to set one up?" Driven by the orchestrator, not a rules engine.

7. Document ingestion
v1: Drop folder + voice confirmation
A watched local directory (~/felix/inbox/) is the primary ingestion surface. When a file appears, Felix announces it at the next interaction and asks which Expert should own it. On confirmation, Felix chunks, embeds, and stores the document in the local vector store.
felix/
├── inbox/       # Drop files here — Felix watches this
├── documents/   # Processed and indexed documents
└── archive/     # Documents removed from active context
Ingestion pipeline
File detected (watchdog)
  → File type detection (PDF, docx, txt, md)
  → Text extraction (PyMuPDF for PDF, python-docx for docx)
  → Chunking (RecursiveCharacterTextSplitter, 512 tokens, 64 overlap)
  → Embedding (via ModelProvider embedding endpoint)
  → Vector store upsert (pgvector on local PostgreSQL)
  → Metadata record (filename, expert_owner, ingested_at, chunk_count)
  → Voice + app confirmation to user
Vector store
pgvector on the existing PostgreSQL instance. No separate vector database required for the prototype. Migration to Weaviate or Qdrant is straightforward if scale demands it.
Stretch: Gmail attachment detection
A future Lens watches for emails with attachments matching configured patterns and auto-stages them in the inbox folder for confirmation. Uses the existing Gmail integration — no new email address or service required.

8. Hardware
Prototype (Raspberry Pi 5) — development only
ComponentChoiceNotesBoardRaspberry Pi 5 (8GB)Development platform only — not representative of productionMicrophoneReSpeaker USB mic arrayNoise cancellation, strong Pi community supportSpeakerUSB or 3.5mmTTS playbackStorage64GB microSD (A2 rated)A2 spec required for acceptable random I/OWake wordPorcupine (Picovoice)On-device, <1% CPU on Pi 5, custom wake word supportOn-device modelGemma 4 E2B Q4_0~3.2GB RAM — prototype onlyClient languageGoSingle compiled binary, goroutine concurrency for listen + stream pipeline
Production hardware (target — TBD)
Purpose-built device with dedicated NPU or GPU compute, sufficient RAM to run Gemma 4 at a larger parameter count without quantization compromise, fast NVMe storage for model loading and vector store. Consumer desktop form factor — designed to be sold in stores. Full specification is out of scope for the prototype phase but must be kept in mind as an architectural constraint throughout software design.

9. Backend stack
LayerTechnologyJustificationLanguagePython 3.12AI/ML ecosystem depth. Anthropic SDK, Whisper, document parsing all nativeAPI frameworkFastAPIAsync-first, auto-generated OpenAPI docs, type hints throughoutWebSocketFastAPI native (Starlette)Low-latency bidirectional for voice pipeline. No extra dependencyModel inferenceVia ModelProvider interfaceOllama locally, Felix Cloud in Tier 3. No hard model dependencyAgent orchestrationAnthropic SDK (direct)More debuggable than abstraction layers. Demonstrates platform depthSTTWhisper (via STTProvider)Open source, high accuracy, runs locallyTTSVia TTSProviderCoqui locally, Polly or ElevenLabs in cloud tierQueueVia QueueProviderRedis RQ locally, SQS in cloudDatabasePostgreSQL + SQLAlchemy + pgvectorRelational state + vector store in one engineContainerizationDocker + Docker ComposeDev/prod parity. Compose for local, ECS Fargate for cloud tierObservabilityOpenTelemetry + provider log sinkStructured tracing from day one. Sink adapts to deployment tierSecretsVia SecretsProviderEncrypted local file or AWS Secrets Manager

10. Provider abstraction layer
All infrastructure services and model inference are accessed through abstract interfaces. This is what makes Felix deployment-agnostic across all tiers.
InterfaceLocal providerCloud providerModelProviderOllamaLocalProviderFelixCloudProvider, AnthropicProviderStorageProviderLocal filesystemAWS S3QueueProviderRedis RQAWS SQSSecretsProviderEncrypted local fileAWS Secrets ManagerTTSProviderCoqui TTSAWS Polly / ElevenLabsSTTProviderWhisper (local)Whisper (backend) / AWS Transcribe

11. Directory structure
felix-backend/
├── api/
│   ├── gateway.py              # FastAPI app + WebSocket handler
│   └── auth.py                 # JWT auth for device sessions
├── orchestrator/
│   ├── felix.py                # Core orchestrator logic
│   └── router.py               # Intent detection → Expert routing
├── experts/
│   ├── base.py                 # Abstract Expert class
│   ├── registry.py             # Load, validate, and list blueprints
│   ├── instantiator.py         # Blueprint + user context → Expert instance
│   ├── lifecycle.py            # Suspend, resume, kill logic
│   └── base_felix.py           # Base Felix (email + calendar + daily brief)
├── lenses/
│   ├── base.py                 # Abstract Lens class
│   ├── adhd.py
│   └── humanizer.py
├── blueprints/                 # Official blueprint YAML files (shipped with Felix)
│   ├── job_hunt.yaml
│   ├── nutrition.yaml
│   └── fitness.yaml
├── ingestion/
│   ├── watcher.py              # Watchdog folder monitor
│   ├── extractor.py            # PDF, docx, txt → plain text
│   ├── chunker.py
│   ├── embedder.py
│   └── vector_store.py         # pgvector read/write
├── integrations/
│   ├── gmail.py
│   ├── gcal.py
│   ├── indeed.py
│   └── anthropic_client.py
├── providers/
│   ├── model/
│   │   ├── base.py
│   │   ├── ollama_local.py
│   │   ├── ollama_network.py
│   │   ├── felix_cloud.py
│   │   └── anthropic.py
│   ├── storage/
│   │   ├── base.py
│   │   ├── local.py
│   │   └── s3.py
│   ├── queue/
│   │   ├── base.py
│   │   ├── rq.py
│   │   └── sqs.py
│   ├── secrets/
│   │   ├── base.py
│   │   ├── local.py
│   │   └── aws_secrets.py
│   ├── tts/
│   │   ├── base.py
│   │   ├── coqui.py
│   │   └── polly.py
│   └── stt/
│       ├── base.py
│       └── whisper.py
├── voice/
│   ├── stt.py
│   └── tts.py
├── data/
│   ├── db.py
│   └── models.py
├── observability/
│   ├── tracing.py
│   └── logging.py
├── config.py
├── docker-compose.yml
├── docker-compose.cloud.yml
└── Dockerfile

felix-pi/                       # Go client — prototype hardware layer only
├── main.go
├── wake/                       # Porcupine wake word detection
├── audio/                      # Capture + WebSocket streaming
└── playback/                   # TTS audio output

12. Abstract base classes
Expert
pythonclass Expert(ABC):
    name: str
    blueprint_id: str
    user_context: UserContext

    @abstractmethod
    async def handle(self, intent: str, context: ExpertContext) -> ExpertResponse:
        ...

    @abstractmethod
    async def on_suspend(self) -> None:
        ...

    @abstractmethod
    async def on_resume(self) -> None:
        ...

    @abstractmethod
    async def on_kill(self) -> None:
        ...

    @abstractmethod
    async def health_check(self) -> bool:
        ...
Lens
pythonclass Lens(ABC):
    name: str
    always_active: bool = True

    @abstractmethod
    async def apply(self, response: FelixResponse, session: UserSession) -> FelixResponse:
        ...
ModelProvider
pythonclass ModelProvider(ABC):
    tier: ComputeTier

    @abstractmethod
    async def complete(self, messages: list[Message], system: str) -> str:
        ...

    @abstractmethod
    async def embed(self, text: str) -> list[float]:
        ...

    @abstractmethod
    async def health_check(self) -> bool:
        ...

13. WebSocket message protocol
Client → server:
json{
  "session_id": "user_abc123",
  "audio_chunk": "<base64 binary>",
  "is_final": false,
  "timestamp": 1711234567
}
Server → client:
json{
  "response_text": "You have 3 unread emails and a meeting at 2pm...",
  "audio_stream": "<base64 TTS audio>",
  "expert_activated": "job_hunt",
  "compute_tier_used": 1,
  "actions": [
    {"type": "email_flagged", "id": "msg_xyz"},
    {"type": "expert_instantiated", "blueprint": "job_hunt"},
    {"type": "document_ingested", "filename": "resume_v2.pdf", "expert": "job_hunt"}
  ]
}

14. Design principles

Privacy-first — On-device is the default. Cloud is opt-in. No personal data in logs. Provider abstraction ensures no vendor lock-in.
Scalability — Stateless API services. All state in PostgreSQL. Experts are independently lifecycle-managed. Blueprint registry scales independently of the runtime.
Reliability — Circuit breakers between Felix and each Expert. Graceful degradation if an Expert or compute tier is unavailable. Queue decouples Expert calls from the real-time voice pipeline.
Availability — Local: Docker auto-restart policies. Cloud: ECS Fargate multi-AZ, health checks, auto-restart.
Durability — All persistent state in PostgreSQL with automated backups. Redis ephemeral only. Expert context and document vectors survive restarts.
Observability — OpenTelemetry distributed tracing from day one. Every Expert instantiation, Lens application, blueprint load, and inference call is a traced span.


15. Stretch goals
GoalDescriptionPersistent memoryFelix remembers context across sessions and follows up on open itemsGmail attachment auto-ingestionAuto-stage email attachments matching configured patterns for confirmationExpert suggestionsFelix proactively suggests blueprints based on detected conversation patternsFelix CloudHosted compute tier with subscription billingBlueprint registry expansionGrow the official blueprint library over timeCommunity blueprint importApp UI for importing and validating GitHub-hosted blueprintsMulti-deviceMultiple Felix devices in a home sharing the same backend and user contextMulti-userPer-person Lenses and Expert configs within a household, voice-based routingMobile companion appiOS and Android in addition to desktopProduction hardwarePurpose-built device spec, NPU selection, industrial design

16. Out of scope (prototype)
Production hardware design. Multi-user support. Felix Cloud billing infrastructure. Community blueprint marketplace UI. Mobile companion app. Fine-tuning or custom model training. Dedicated vector database.

