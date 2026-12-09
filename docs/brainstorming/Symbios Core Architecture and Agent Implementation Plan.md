**8 December 2026 · Block world.** The design is approved. Plans 1 and 2 are implemented on `block-world/base`. Plan 3, the viewer migration, is a draft for Jérôme’s review. The branch is separate from `main`.

Symbios is a persistent creative artificial-life universe inspired by Pino the Bird. Its voxel inhabitants develop their own interests, memories, projects, artistic expressions, inventions and relationships. The purpose is to see how an intelligence chooses to live and create, not whether it can survive a demanding simulation. The world continues without browsers or human prompts; real measurements may influence its ecology without dictating it.

**Creative-first direction agreed 9 December 2026.** Keep the voxel world abstract and understandable: a small set of composable, discoverable laws and expressive primitives, not thousands of physical or biological parameters. Survival is a lightweight background rhythm; routine care is mostly local and automatic so cognition can focus on exploration, learning, creativity, communication and freely chosen activities. No scripted career, mandatory productivity target or survival challenge. Humans are visitors, never gods or creature controllers. The live world's evolution belongs to its natural systems and inhabitants; controlled experiments belong in isolated World Lab worlds.

Architecture references: [Cognitive Architecture and Emergent Intelligence](https://chatgpt.com/space/page_b207396a635c8191a8285293fc0de08b) · [Universe Engine, Ecology and World Lab](https://chatgpt.com/space/page_fdac3052755c8191969cfb943a7893f7). These guide future initiatives; preserve the active block-world implementation and review gates.

Creatures will be able to dig tunnels, breach banks and build on the island. Go commits each change on a deterministic tick. Every open viewer must show the same blocks and water, and the island keeps running when the last viewer closes. This Page summarizes the direction. The amended design and ADR 0012 govern implementation. [Amended design](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/docs/superpowers/specs/2026-12-08-block-world-design.md) · [ADR 0012](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/docs/adr/0012-block-world.md)

**Next review.** Plan 3 moves the browser from the heightfield to the block download already served by Go. One decision needs a ruling before implementation. The amendment calls for a version bump in every plan. The draft proposes keeping wire version `2.0.0` when retiring the disk-only terrain v3 schema, and the roadmap assigns `2.1.0` to Plan 4. Visual approval comes later, after the M2 captures. [Plan 3 for review](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/docs/superpowers/plans/2026-12-08-block-world-3-viewer-on-blocks.md)

# 1. Architecture decisions

| Area | Direction | Rationale |
| - | - | - |
| Authoritative simulation and runtime | Go | Deterministic headless execution, long-running process, simple deployment, efficient concurrency |
| Cognition worker | TypeScript / Node.js, official OpenAI SDK (`openai`) | Responses API, Structured Outputs, configurable models, rule fallback |
| Observer | TypeScript and Three.js; WorldBox-inspired inspection and visitor presence | Authoritative read-only world projections; separate, bounded visitor information channel |
| Graphics | Three.js WebGL2 | Compare the same island and camera on the M2 |
| Wire contracts | Versioned JSON Schema, OpenAPI for HTTP, generated Go/TS types | One language-neutral boundary, validated messages |
| State and history | PostgreSQL; Go owns authoritative writes | Transactions, checkpoints, event history, telemetry |
| Live transport | HTTP snapshots, block downloads and event pages for Plan 3. Wave 1D owns the WebSocket stream. | The viewer can verify and recover its state over HTTP |
| IoT | MQTT / Mosquitto; ESP32 firmware in C++ | Real and synthetic sensors use the same ingress |
| Development | Go modules, pnpm workspaces, Docker Compose, CI | Small number of deployables; no distributed queue or Kubernetes |

Go is a design choice, not a performance requirement proven by benchmarking. Use the official OpenAI JavaScript/TypeScript SDK directly in the cognition worker, behind a small MindProvider interface. No Vercel AI SDK or additional agent framework is required for Genesis. Keep cognition separate from Go and do not duplicate intelligence logic across languages. The initial deployment is two backend processes plus the web UI, database and optional MQTT broker. The TypeScript worker is the existing Genesis baseline; the cognition subpage proposes an interface-first evaluation of a Go cognitive kernel and five reasoning mechanisms before any migration. The simulation subpage proposes modular extraction of the Go world and a separate World Lab, not a mandatory service split.

```mermaid
flowchart TD
  UI[Observer browser] <-->|HTTP now, WebSocket planned| GO[Go authoritative runtime]
  GO <-->|Versioned observations and proposals| MIND[TypeScript cognition worker]
  MIND --> LLM[OpenAI Responses API]
  GO <--> DB[(PostgreSQL)]
  ESP[ESP32 and synthetic devices] --> MQTT[MQTT broker]
  MQTT --> GO
  GO --> CAP[Capability policy gateway]
  CAP -. future .-> BOX[Isolated workshop and actuators]
```

## Authority and dependency rules

- Go is the only authority for world state, biological needs, action acceptance and durable world events. It owns mind persistence through a narrow interface, validates proposed cognition changes and serializes accepted commands. Visitor presence, messages and drawings enter only through validated informational events; no visitor may issue physical action commands or administrative mutations.

- The world package has no dependency on networking, databases, AI or renderer code. Use deterministic inputs, fixed steps, seeded PRNG, stable iteration order and explicit simulated time.

- The cognition worker consumes bounded observations and memory context; it proposes decisions, goals and memory/journal changes. It never directly writes world state, launches arbitrary processes or accesses host credentials.

- The observer reads Go’s state. It may interpolate poses between samples and animate a creature’s stride. Only committed changes from Go can alter the blocks, water, inventory or outcome of an action.

- Sensor ingest and capabilities do not bypass action validation. New tools and physical actuation are separate authorization domains.

- Avoid premature service decomposition, ECS frameworks and physics engines. Use small composable data components and explicit package boundaries. Choose libraries only after checking compatibility and licensing.

# 2. The living world

## Initial habitat

A compact, richly rendered voxel island with woodland, pond or stream, garden, shelter, workshop and observatory. Begin with a small original creature and no assigned career, mission or scripted personality arc. Interests and goals emerge from experience. Terrain and objects persist; nature is not a fixed backdrop. Provide accessible resources and simple maintenance so ordinary life leaves room for freely chosen projects, artistic expression, discovery and rest.

Genesis supports one creature and one habitat. Prioritize a simple living ecology with day/night, seasons, sunlight, rain, water and vegetation responding to a few intelligible rules. Biological maintenance should be forgiving: a small energy/rest/needs model with automatic familiar routines, not detailed nutrition, anatomy, disease or harsh survival pressure. Permanent creature death, genetic simulation and additional worlds are deferred; they are not design goals for Genesis.

## World model

The island covers 256 m × 256 m. Go stores it as 512 × 80 × 512 blocks at 0.5 m per side, grouped into 16³ chunks. The world manifest fixes the material order. Creatures, resources and furniture keep stable entity IDs. The approved design makes the ground, cottage and ruins editable blocks. Plan 6 converts the original cottage and ruins.

Coordinates are in metres, with Y up and the volume starting at (−128, −8, −128). Go finds standable cells in three dimensions, so a bridge deck and the passage beneath it can both be valid routes. A normal step climbs one block, requires four blocks of headroom and can wade through one block of water. Placement uses the same 0.5 m grid.

World systems: clock, navigation, metabolism, resources, ecology, environmental mapping, action lifecycle, inventory and bounded placement. Biological values are computed, never invented by the model.

## Clock and action lifecycle

Start with a fixed 10 Hz authoritative simulation step for movement and 1 Hz biological/ecology updates (configurable). The browser runs independently, targeting smooth rendering. Virtual time defaults to real time; headless tests support acceleration and fixed scripted decisions. Never let a slow provider block world ticks.

Commands are idempotent. A command carries an ID, creature ID, action kind, typed parameters, observation revision and expiry. The runtime validates current preconditions, permissions and target existence, then schedules work. States: requested → accepted → running → completed, failed or cancelled; invalid commands are rejected. Long actions have progress, bounded duration, interruption rules and explicit outcomes. Duplicate command IDs return the previous outcome without repeated side effects. Stale plans must be revalidated at execution.

The original action set includes move_to, inspect, gather, eat, drink, rest, sleep, plant, water, craft (fixed recipes), place (bounded) and wait. Plan 4 adds `dig` and `build_block` to the mind’s choices. Go checks the target, reach and inventory. Digging yields material, crafting transforms it, and building consumes it. Journal writing and memory updates are cognition proposals, not physical world actions. Do not pretend a creature performed an action until it is accepted and completed by the world.

## Perception and autonomy

A creature receives its bodily state, nearby observed entities, known places, recent relevant events, local environment and currently feasible actions. No global entity dump or hidden observer data. The observer may inspect the entire island; the creature must discover it. Define visibility/range rules and world knowledge independently of rendering.

# 3. Protocol and persistence

## Freeze the language-neutral contract first

Canonical wire schemas live in `contracts/v1/`. Generate the Go and TypeScript bindings, validate messages on receipt and before sending, and check generation drift in CI. For the block-world base, the amendment permits breaking edits in place, including removals, with no stored-data migration. ADR 0012 defines the block encoding and shared fingerprint vectors.

Required schemas: WorldManifest, Entity, CreatureBody, Observation, ActionDefinition, ActionCommand, ActionOutcome, WorldEvent, WorldSnapshot, EntityDelta, Goal, Memory, JournalEntry, DecisionRequest, DecisionProposal, SensorReading, DeviceStatus, EnvironmentMapping and CapabilityDefinition.

| Contract | Required semantics |
| - | - |
| WorldManifest | Protocol version, world ID, block and material rules, and available action schemas |
| Observation | World ID, tick/revision, creature state, bounded visible entities, available actions, local environmental variables and relevant event refs |
| DecisionRequest | Unique request ID, observation, retrieved memory context, active goals, current budget and deadline |
| DecisionProposal | Request ID, typed candidate action or plan, goal/memory changes and brief inspectable rationale; no hidden reasoning trace |
| ActionOutcome | Command ID, lifecycle status, reason code, progress, applied revision and event references |
| WorldEvent | Durable monotonic sequence, simulation tick, wall time, world ID, actor/subject IDs, typed payload, correlation ID |
| WorldSnapshot | Protocol version, tick, epoch, projection revision, durable event cursor, entities, environment and block revision/fingerprint. Heartbeats also carry the block summary. |
| BlockWorld | Full or requested chunks, volume, ordered materials, water bodies, props, scatter seed, cursor and world fingerprint. Go and TypeScript verify the same bytes. |
| EntityDelta | Stream revision, base revision, changed entities/poses and removals; transient, not a durable event |
| SensorReading | Device/sensor ID, metric, value, unit, captured and received times, quality and optional sequence |

Specify integer timestamp units and finite numeric ranges. Establish stable ID formats, nullability, coordinate system, error codes, schema compatibility policy and example payloads in the foundation PR.

## Persistence and restart semantics

PostgreSQL stores world configuration, checkpoints, event log, accepted commands, creature identity, goals, memories, decisions, journal entries, telemetry, device metadata, capability definitions and usage ledger. Use migration tooling (e.g. SQL migrations and sqlc or a comparable reviewed Go DB layer). No dedicated vector database initially.

Store atomic checkpoints and semantic events, not every rendered frame. Commit durable semantic mutations, accepted/completed command records, event sequences and matching state/checkpoint data together; broadcast durable events only after commit. For continuous motion, persist periodic consistent checkpoints (initial target one second, benchmark and tune); restart resumes the last committed state, not an uncommitted rendered pose. Persist pending actions, dedupe IDs, RNG state and inference reservations. Use a single active runtime writer per world; prevent duplicate startup writers. Do not retroactively advance offline simulation by default. Plan 2 checkpoints store changed chunks and water state against the installed starting bundle. Restore requires the matching bundle to reproduce the same world.

Reconnection uses three distinct numbers. The projection revision tracks poses within an epoch, the event cursor tracks all durable events, and the block revision tracks changes to blocks or water. The Plan 3 draft backfills missing events, requests a known bad chunk via `?chunks=`, and reloads the full block world when the mismatch cannot be localized or verified. A response from an old epoch cannot replace the active world.

# 4. Cognition and memory

The creature has a mind with persistent identity, configurable traits, biological needs from Go, psychological drives, goals, beliefs, relationships and memory. It begins unnamed or with a temporary identifier and may propose its own name. Do not script its hobbies, beliefs or discoveries. Its body and maintenance needs remain deliberately abstract; no required hunger-management loop or survival optimization. Give it expressive tools for original spatial, visual, written and functional creations, and autonomy to socialize or simply rest.

The current worker baseline separates cognition into deterministic routine/maintenance policy, inexpensive deliberation and occasional capable-model reflection. The future cognition initiative extends this to native reasoning, acquired reasoning, semantic decisions, small LLM reasoning and deep LLM reasoning; see the companion subpage. Routine care should normally be inference-free, leaving reasoning for self-directed creation, discovery and communication. Movement, action duration and resource rules never require inference. Implement `OpenAIMindProvider` with the official `openai` npm package and Responses API, alongside `RuleBasedMindProvider` for offline operation and deterministic tests. Configure separate deliberation and reflection model IDs and reasoning effort settings; select eligible models by measured quality, latency and credit consumption. Use strict Structured Outputs derived from the canonical decision schema, validate again in Go, and handle refusals, incomplete responses and API errors explicitly. Symbios owns memory and context assembly; provider conversation state is not authoritative. See the [official SDK](https://github.com/openai/openai-node) and [Structured Outputs guide](https://developers.openai.com/api/docs/guides/structured-outputs?api-mode=responses). Psychological drives evolve using documented rules; identity changes are validated proposals. The mind should be able to continue pursuing a goal over days without re-prompting for each movement.

## Memory and journal

Use working context, episodic memory, semantic facts, spatial knowledge, procedural knowledge and autobiography as logical types (not six separate databases). Each record has source event IDs, creation time, importance, relevant entities and confidence/provenance where appropriate. Separate actual observations from hypotheses and generated reflections. Retrieve with bounded recency, importance and entity relevance; consider embeddings only after measuring retrieval shortcomings.

Goals include ID, motivation, priority, status, creation time, optional parent and completion criteria. Journal entries are authored expressions, not authoritative facts. On sleep or a meaningful milestone, reflect on experiences, consolidate memories, reconsider goals and optionally write a journal entry. Keep an inspectable distinction between observed events, model-generated hypotheses and confirmed outcomes. The creature need not journal at every decision.

## Scheduler and model safety

The Go scheduler tracks active actions and decides when to request cognition: completion, significant event, urgent need, blocked goal, or configurable idle threshold. Permit at most one outstanding deliberation per creature. A decision includes a request ID, deadline and revision; late responses may be rejected or revalidated. Retry with backoff and bounded attempts. When inference is unavailable, use the deterministic fallback without inventing successful decisions.

Jérôme reports receiving $100 in free OpenAI API credits monthly. Design Genesis around that allowance. Proposed defaults: $100 monthly maximum, $90 application stop threshold including outstanding reservations, and a $10 buffer for other API usage and billing uncertainty. Pace spending across the actual credit period (approximately $3/day for 30 days at the $90 threshold), with configurable reset date/time, remaining credit and pricing. Prioritize meaningful cognition rather than maximizing requests. Paid overage is not authorized; verify eligible models, credit expiry/reset and other project usage before unattended operation.

Use a durable usage ledger with atomic cost reservations, reconciliation against input/cached/output token usage including billed reasoning where applicable, bounded contexts and output, and a current price table. Disable automatic SDK retries or budget each attempt. Count timeout costs conservatively until reconciled. Never start a request if its estimated upper-bound cost plus outstanding reservations exceeds the budget. Prefer a dedicated project and reconcile against platform usage; the application cap is not a provider-enforced guarantee against all charges. Expose daily/monthly spend, remaining budget, usage by model/cognition mode and projected run rate in Admin. Exhausted budget triggers rule-based fallback. Keep credentials server-side; treat external content and sensor metadata as untrusted data. Log model, request ID, latency, token usage, outcome and short rationale, not private chain-of-thought or secrets.

# 5. The 3D experience

## Art direction and experience target

The island should read at two distances. At island scale, broad bands of sage grass, tan dirt and cool grey stone show the shape of the land. Up close, the sprout, furniture and fixtures show original 0.0625 m voxel detail, eight art voxels per world block. The updated study provides model contact sheets, icons, measurements and a palette for comparison. Build Symbios geometry, textures and names from the observations. Keep the study’s models, icons and renders out of the project and its captures. [Pinned voxel study](https://github.com/Neofox/voxel-study/tree/5b10d158f3cb2ac44c246576a0603b68f6153604) · [Study notice](https://github.com/Neofox/voxel-study/blob/5b10d158f3cb2ac44c246576a0603b68f6153604/NOTICE.md)

The user should be able to leave it running as a living diorama, follow the creature seamlessly, watch it work or sleep, inspect the objects it made and discover what changed since yesterday. Default to an elevated orthographic or near-orthographic three-quarter camera with smooth rotation, zoom and pan. Allow close-up perspective views and roof/wall cutaways for indoor activity. Include an unobtrusive cinematic observer mode with auto-follow, manual orbit/pan/zoom, camera bookmarks and a clean fullscreen option. No player-control mechanics by default.

## Rendering and asset architecture

- Use the existing Three.js/WebGL2 scene, camera and entity registry for Plan 3. Keep the creature, cottage and lighting rig in the comparison captures so terrain and water changes can be judged in isolation.

- Author original voxel models on the fine art grid and keep their editable sources and palette in the asset pipeline. Export optimized glTF/GLB meshes with vertex colors or palette textures and stylized matte materials. Use an asset manifest with version, dimensions, bounds, animation clips, attachment points, license and provenance. Keep editable voxel sources and optimized runtime exports separate. Merge hidden/adjacent coplanar faces as appropriate; do not instantiate one mesh per voxel. Validate nav geometry and collision footprints against simulation coordinates. Make modular asset definitions machine-readable for future creature-authored furniture and construction.

- The Plan 3 draft draws exposed block faces in 32 m render regions, with greedy meshing, two levels of detail and baked corner shading. Grass has a flat top and a thin side lip. Stone changes band every three block layers. A shared `Ground` query finds support at the creature’s elevation, so a roof overhead cannot lift its feet. The plan removes `TerrainData`, the heightfield mesher, the terrain v3 schema/export and the day replay’s height sampling after their last consumers move.

- Water surfaces are flat, translucent and clipped to the fluid footprint. Go supplies each body’s level in integer millimetres. The viewer keeps a static fall visible in Plan 3. Plan 5 adds volume-conserving flow, wetness and waterfall particles. Plan 7 owns cascaded shadows, sky, fog and level-slice cutaways.

- Creature: rigged or procedurally articulated original voxel creature with distinctive silhouette, segmented block-built limbs and readable expressions, consistent scale, idle/walk/run/sleep/eat/drink/gather/work animations, action-driven transitions, head gaze, foot placement where practical, held-object attachment and subtle expression. Gracefully handle missing animations. No invented completed actions from cosmetic animation.

- Dynamic environment: render growing plants, depleted resources, placed objects, harvested items and day/night state from server data. Effects such as wind sway are cosmetic; persistence belongs to Go.

## Real-time rendering and performance

The Plan 3 draft loads a runtime snapshot and `/blocks` for the same world and epoch, verifies the full download against Go’s summary, and catches up from durable event pages. The normal viewer uses the live runtime. Explicit replay uses recorded poses and a matching block download. A failed live load shows its status. Later WebSocket deltas can feed the same observer while poses interpolate between authoritative samples.

Use instancing for repeated vegetation/props, frustum culling, appropriate LOD, texture compression, mesh optimization, efficient shadows, lazy loading and adaptive resolution. Avoid allocating per frame. Expose render metrics (FPS, frame-time percentiles, draw calls, triangles, memory where measurable). Set a quality preset that targets 60 FPS at 1080p on Jérôme's M2 MacBook in a modern browser, with an adaptive 30 FPS fallback on slower devices; this is an acceptance target, not a measured guarantee. Test desktop Safari and Chromium, and basic responsive mobile observer access. Profile a 30-minute scene run for leaks and stutter.

## Viewer proof and visual approval

The existing island, cabin, garden, sprout animations and camera bookmarks provide the visual baseline. Plan 3 runs the live viewer and recorded captures through the same block store and scene. It also checks the space below a bridge, the creature’s feet at the bank and water beneath the deck.

On the M2, compare before/after captures at the island, home, cabin and creature bookmarks with the same browser, camera, time and quality settings (1600 × 900, DPR 2). Whole-island median GPU time must be no worse than the heightfield baseline. Measure cold load separately from warm reload and run the 30-minute soak. Jérôme’s approval of the captures is a separate gate from approval of the implementation plan.

The Plan 2 follow-up maps all 30 heightfield consumers, their replacements and their tests. It also records the CI and PostgreSQL 18.7 baseline and the codec disagreements to account for during migration. [Viewer inventory and baseline](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/docs/superpowers/plans/2026-12-08-block-world-2-followups.md) Background on other renderer options is available in the [Three.js manual](https://threejs.org/manual/pages/webgpurenderer) and the [React Three Fiber migration guide](https://r3f.docs.pmnd.rs/next/migration/v10).

# 6. Observer application

Use WorldBox as a reference for the interaction model, not for copied assets or god-mode controls. Provide smooth zoom from the island overview to close inspection of individual creatures, plants, constructions and artifacts. The creature inspector includes Overview (identity, characteristics, current activity/project), Mind (goals, beliefs and source-linked knowledge), Skills, Inventory, Relationships, Journal and History; display meaningful summaries rather than private model reasoning. Artifacts expose creator, name, date, material/content and recorded history where appropriate. A searchable timeline and gallery surface significant discoveries, creations and encounters. The environmental observatory shows effective simulated conditions; private device readings and operations remain separate.

## Visitor experience

Opening the client creates an appropriately scoped, perceptible visitor presence, initially non-physical and non-colliding. Every admitted visitor can be noticed by inhabitants and leave text or drawings through a bounded informational channel. A returning identity can be recognized if the visitor chooses a persistent identity; anonymous sessions may be ephemeral. Visitors can observe, communicate and contribute information, but cannot edit terrain, spawn items or resources, possess or direct creatures, assign mandatory goals, modify laws, or control time. Inhabitants decide whether to engage, remember, ignore or take inspiration from a contribution. A drawing or message is not an authoritative physical object or instruction; any physical realization must be created by the inhabitants under normal rules.

Use server-authoritative presence/expiry, content moderation, rate limits, safe display, provenance, privacy controls and untrusted-input handling. Avoid forcing a model call for each visit/message. Keep operator and lab tools private, separate from the visitor client. No live creative-mode or god-mode UI.

Add a 'since last visit' summary generated from actual events, not a fabricated narrative. Genesis need not store full visual replay frames, but event/tick references should enable future replay. Use a fixture stream for frontend development and screenshot regression tests. Provide reconnect, paused world, empty world, stale telemetry and model-offline states. Private sensor details, logs and human identifiers must not be public by default.

## API

Plan 2 serves `GET /v1/worlds/:id/blocks` for the full island and the `?chunks=` query for selected indices. Other HTTP endpoints include `/v1/worlds/:id/snapshot`, `/v1/worlds/:id/events?after=`, `/v1/creatures/:id`, `/v1/creatures/:id/goals`, `/v1/creatures/:id/memories`, `/v1/creatures/:id/journal`, `/v1/devices`, `/v1/devices/:id/readings`, `/healthz`, `/readyz`. Wave 1D’s planned `/v1/worlds/:id/stream` WebSocket carries typed snapshot/delta/lifecycle messages and heartbeat. The UI should expose reconnection and version incompatibility clearly. Live observer endpoints are read-only with respect to physical world state. Future visitor endpoints accept only bounded presence, text and drawing events with provenance. Pause, step, acceleration and parameter experiments belong to isolated World Lab instances. Restrict live operator functions to authenticated technical maintenance, recovery and deployments, never discretionary world editing or creature control; record operational changes. Do not expose arbitrary world-state mutation APIs.

Local development remains loopback/private; the settled LAN-only Genesis deployment is not authorization to publish the service. Future wider visitor access uses a separately reviewed public boundary, redacted projections, moderation, rate limits and auth/access policies. Anyone admitted to the visitor client can be perceptible and leave informational contributions, without gaining simulation privileges.

# 7. IoT and environmental bridge

Existing hardware inventory: MH-Z19-family CO₂ sensor, several ESP32 boards including ESP32-WROOM-32U DevKitC, five BH1750 light modules, four capacitive soil moisture sensors, DHT22 temperature/humidity module, four pumps and tubing, relay, 5V USB fan and Raspberry Pi Zero W. Exact pump/relay ratings and CO₂ sensor variant must be checked before wiring. The Pi can be a lightweight MQTT gateway, not the main simulation host. Existing bedroom CO₂ telemetry may be adapted if its interface is available.

In Genesis use synthetic sensors first, then one real ESP32 (BH1750 light or existing CO₂) with device identity, freshness, units and quality indicators. Additional devices and multiple biomes follow once the pipeline is reliable. The environmental dashboard must remain useful independently of the creature.

| Sensor | Raw telemetry | Example virtual mapping |
| - | - | - |
| BH1750 | Lux | Daylight / photosynthesis availability |
| DHT22 | °C, relative humidity % | Climate and atmospheric moisture |
| Capacitive soil moisture | Calibrated relative reading | Soil water availability |
| MH-Z19 | CO₂ ppm | Configurable atmospheric variable |

Map readings through configurable normalization, smoothing, bounds, influence weights, time-of-day baseline and freshness policy. Real, simulated and hybrid modes use the same effective-environment contract. Persist raw values separately from effective simulation inputs. Missing, invalid or stale readings fall back gradually; never kill the virtual ecosystem because Wi-Fi failed. Record mapping version and provenance for reproducibility.

MQTT topics: `symbios/devices/{deviceId}/telemetry`, `/status`, future `/commands` and `/ack` on the same prefix. Authenticate devices, scope publish/subscribe permissions, validate units/ranges, handle duplicates and timestamps, apply backpressure. Use local broker with private access; no anonymous public ingress. Firmware and telemetry can be tested with recorded sensor fixtures before hardware integration.

# 8. Future agency and safety

Later the creature can create virtual objects, write scripts, develop its own tools, maintain a separate GitHub workshop repository and exchange messages with the external world. Give it a genuine programming workshop with scoped APIs, not a shell on the host. Define capabilities by versioned ID, input/output schemas, effect class, allowed targets, quotas, approval requirements and auditable results. A creature may propose a tool; installation is a separate reviewed operation. Prioritize creative agency: voxel building and sculpture, drawing surfaces, text/signs/books, simple composable interactive artifacts and visitor communication before complex physics, hardware actuation or survival features. Visitor contributions remain informational; the creature independently chooses what to do with them.

The core repository, policy, secrets, host and database are inaccessible to creature-authored code. Use isolated disposable execution environments, limited CPU/memory/disk/runtime, network denied by default, scoped credentials, dependency restrictions, no host mounts and reviewed promotion. A dedicated bot or scoped GitHub App may write only to the workshop repository. Never grant repo administration or unrestricted network access. Public publishing, payments and sensitive actions require separate explicit approval. Do not expose private apartment data in its public journal by default.

Physical actuation is deferred. Later, the creature requests irrigation or airflow; an independent hardware controller validates allowed device, runtime, cooldown, cumulative limits, sensor freshness, manual override and safety interlocks. Pumps need appropriate driver, supply, flyback protection, water-level and leak safeguards. GPIO must not directly power pumps. Default to fail-closed on lost communications. Start with low-voltage supervised experiments; no unsupervised high-risk or mains actuation. The creature cannot alter safety rules.

# 9. Repository and ownership

```text
symbios/
  AGENTS.md
  contracts/v1/            # canonical schemas, OpenAPI, fixtures
  generated/go/            # generated Go bindings
  packages/contracts/      # generated TypeScript bindings
  cmd/runtime/             # Go composition root
  internal/blocks/         # block codec, validation and fingerprints
  internal/world/          # deterministic simulation and block navigation
  internal/runtime/        # scheduler, action orchestration
  internal/store/          # PostgreSQL persistence
  internal/api/            # HTTP and live transport
  internal/telemetry/      # MQTT and environment mapping
  internal/capabilities/   # policy interfaces and registry
  apps/mind/               # TypeScript cognition worker
  apps/web/                # observer and Three.js scene renderer
  worlds/island/           # world manifest, block rules and seed data
  assets/                  # original assets and installed island.blocks.json.gz
  firmware/esp32/           # optional PlatformIO firmware
  tests/integration/       # full-stack and failure tests
  infra/                   # Compose and broker config
  docs/                    # ADRs, protocol, art guide, runbook
  go.mod
  pnpm-workspace.yaml
```

The repository is the implementation reference. Read the branch’s `AGENTS.md`, architecture, amended design, schemas and applicable ADRs when starting work. Changes outside the block-world roadmap retain their normal owners. [Repository instructions](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/AGENTS.md) · [Architecture](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/docs/architecture.md)

# 10. Coding agent rollout

For the block-world base, one executor follows eight plans in sequence, using a fresh implementer and reviewer per task and a final branch review. The amendment suspends the ordinary path-ownership rule for this work. Fable is excluded from this roadmap. Jérôme reviews Plan 3 before implementation and decides on merging the base after its visual review. [Block-world roadmap](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/docs/superpowers/plans/2026-12-08-block-world-roadmap.md) · [Branch handoff](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/docs/superpowers/plans/2026-12-08-block-world-2-handoff.md)

| Block-world plan | Status on 8 December | Deliverable |
| - | - | - |
| 1 · Foundation | Implemented on `block-world/base` | Generated block contract, shared Go/TypeScript codec and fingerprints, converted island export. |
| 2 · Go world on blocks | Implemented on the branch | Go navigation, placement, chunk-diff checkpoints, full and partial downloads, and block summaries in snapshots and heartbeats. The recorded baseline passed CI and all nine database cases on PostgreSQL 18.7. |
| 3 · Viewer on blocks | Draft for review | Sparse verified store, shared ground queries, block meshes, static water, live and replay paths. Implementation and visual approval are pending. |
| 4 · Digging and building | Planned | The mind chooses validated `dig` and `build_block` actions. Go conserves materials and emits `blocks_changed`. |
| 5 · Water | Planned | Go advances flow and wetness, emits `water_changed`, and supplies waterfall channels. |
| 6 · Buildings and nature | Planned | Convert the cottage and ruins to editable blocks. Add furniture, doors and ladders. Review flora density. |
| 7 · Light, sky and camera | Planned | Cascaded shadows, lamps, sky, fog and level-slice cutaway. |
| 8 · Integration | Planned | Compare two viewers with the real runtime after edits, drift and restart. Exercise digging, crafting, building and breaching a pond. |

### Wider Genesis waves and historical bootstrap assignments

| Wave | Suggested owner | Deliverable and gate |
| - | - | - |
| 0A | Fable 5.2 via Claude Code | Architecture, schema contracts, ADRs, repo scaffold, Go/TS generation, fixtures, CI, AGENTS.md. No broad implementation. |
| 0B | Opus 5.5 via Claude Code | Stonehearth-inspired voxel art and renderer vertical slice, asset pipeline, camera, animated creature, performance benchmark. Use draft agreed fixture contract. |
| 0 review | Fable + Opus cross-review | Resolve scene coordinate conventions, snapshot/delta contract and interface drift. Human visual approval; freeze v1 contract. |
| 1A | Astra | Go world engine, navigation, action lifecycle and deterministic ecology; owns internal/world and world data integration. |
| 1B | Astra or Sol | Go store, migrations, checkpoint and event/command durability tests; owns internal/store. |
| 1C | Sol or Astra | TS cognition worker, rule fallback, official OpenAI SDK, goals, memories, reflection and credit-aware inference; owns apps/mind. |
| 1D | Astra or Sol | Go API/runtime transport and scheduler; owns internal/api and internal/runtime. |
| 1E | Sol or Astra | Observer panels and scene-to-live-data integration; preserve approved art and renderer architecture. |
| 1F | Sol or Astra | MQTT ingestion, synthetic device, freshness/mapping, optional firmware; owns internal/telemetry and firmware. |
| 2 | Lead integration agent | Wire services, compose, security review, schema conformance, end-to-end and recovery tests. |
| 3 | Jérôme + visual lead | Compare live scene to approved visual slice; seven-day autonomous experiment and performance review. |

The wave table records the wider Genesis rollout. Its bootstrap assignments and the two prompts below are historical. The ordinary ownership boundaries still apply to work outside the block-world roadmap. Use the branch handoff and the approved plan for block-world assignments.

## Historical Wave 0A bootstrap prompt

```codex-prompt
Act as lead architect for Symbios. Read this entire Page. Build only Wave 0A: a Go authoritative runtime foundation and TypeScript web/cognition workspace, canonical cross-language schemas, generated bindings, typed fixtures, test infrastructure, package boundaries, ADRs and AGENTS.md. Establish coordinate conventions, action/state semantics, durable event vs transient delta protocol, ownership, security and a small executable smoke test. Coordinate contract examples with the 3D lead, including voxel asset grid, construction bounds and scene transforms. Establish OpenAI SDK adapter boundaries and a durable credit-aware usage ledger for the $100 monthly allowance. Do not implement all simulation or cognition features yet. Record trade-offs, package versions and open decisions. Provide exact build/test commands and a task breakdown with non-overlapping paths. Copy the finalized architecture into docs/architecture.md once repo access exists. Do not claim tests passed unless run. Commit only the foundation and request review before parallel implementation.
```

## Historical Wave 0B art prompt

```codex-prompt
Act as creative director and senior real-time graphics engineer for Symbios. Read this Page, especially sections 2, 3, 5 and 6. Use Stonehearth as the primary art reference: handcrafted voxel forms, stepped terrain, layered materials, chunky foliage, modular buildings, warm lighting, original expressive block-built creatures and an elevated three-quarter camera. Produce a visually exceptional, small living island and expressive original creature, driven by shared synthetic/recorded world snapshots and action events. Establish a consistent voxel grid, palette, editable asset sources, optimized GLB pipeline, modular construction assets, roof cutaways, camera and animation architecture, day/night lighting, water and vegetation. Do not create one mesh per voxel or copy game assets; voxel appearance does not mandate a destructible voxel engine. Compare stable WebGL2 vs WebGPU/TSL where relevant and document the trade-off; prioritize compatibility and visual quality. Target smooth desktop rendering, capture day/night/close-up screenshots, report measured frame times and test reconnection/pose interpolation. Keep simulation logic out of the renderer. Coordinate scene geometry and schema with the foundation agent. Own the scene and asset pipeline; do not implement backend cognition. Request Jérôme's visual approval before expanding the world.
```

## General handoff template for work outside the block-world base

```text
Read the approved architecture, AGENTS.md, ADRs, schemas and fixture tests. Implement only the assigned package and acceptance criteria. Work in a dedicated worktree. Do not modify shared contracts, root config or another agent's package without coordinating with the foundation owner. Use the provided mock/fixture boundaries. Add deterministic tests, integration tests where relevant, validation and failure handling. Run lint, type checks and tests; report commands and actual results. Document known limits, changes and any contract issue. No deferred feature expansion, unrestricted tools or placeholder claims of completion. Submit focused commits for review.
```

# 11. Genesis acceptance criteria

- [ ] One original animated creature explores a visually approved 3D island, and its actions and state reflect the Go server. In the block-world integration run, two viewers must match Go’s chunk fingerprints and water bodies after a mocked mind digs, builds and breaches a bank.

- [ ] Close all browsers; headless simulation continues. Reconnect and recover a consistent snapshot after a revision gap. Drop an event, corrupt a known chunk and restart into a new epoch. Each viewer must recover the committed world.

- [ ] Restart runtime mid-action; restore the latest committed tick, pending action, identity, goals, memory and inventory without duplicate resource consumption.

- [ ] The same seed, scripted decisions and recorded external inputs produce the same state hash and durable events. Checkpoint and restore preserve that result for blocks, wetness, water and inventory.

- [ ] Invalid, expired and duplicate commands are handled safely; two competing commands cannot corrupt state.

- [ ] Stop or slow the cognition worker; the world still progresses with bounded rule-based behavior. Stale model replies and exhausted budgets are handled predictably. Test the OpenAI Responses adapter with mocked success, refusal, timeout, invalid output and reported usage. Verify monthly reservations, rollover, reconciliation and fallback with no further calls after the application cap.

- [ ] A self-generated goal can persist across multiple actions/restarts; journal entries and memory provenance are inspectable. No scripted career needed. Include a freely chosen original creative project (spatial, visual, written or functional), not just a survival routine; demonstrate that maintenance does not dominate paid reasoning or activity.

- [ ] Synthetic sensor flows into charts and effective environment; one authenticated real ESP32 reading works when hardware is available. Stale sensor falls back smoothly.

- [ ] Jérôme approves the Plan 3 island, home, cabin and creature captures. Record the paired M2 GPU measurements, browser compatibility and 30-minute stability. Later look reviews cover the block-built cottage and waterfalls, then day, dusk and night lighting.

- [ ] End-to-end local setup is documented and reproducible with Docker Compose; migrations, tests, health checks and secret handling work.

- [ ] No public sensitive telemetry, arbitrary execution, unrestricted GitHub credentials or hardware actuation in Genesis.

## First seven-day experiment

After automated tests and a short supervised run, let the creature live for seven days. Track budget, decision rate, action success/rejection, stalled goals, repeated action loops, meaningful changes, journal provenance, restart recovery, sensor outages and visual experience. Qualitatively assess whether its history is coherent and goals persist rather than constantly being replaced. This is an experiment, not a claim that the creature is sentient or that long-term interesting behavior is guaranteed. Track the share of actions and inference devoted to routine maintenance versus self-chosen projects, discovery, rest and social/creative behavior; do not impose a creativity quota or reward only productivity. Evaluate original artifacts and coherent responses to optional visitor input once supported.

# 12. Roadmap and open decisions

Genesis Ecology: modular simulation and World Lab, a beautiful voxel island with independent celestial, weather, water, soil and vegetation cycles. Genesis Cognition: one persistent individual with lightweight maintenance, personal interests, original creations, memory, journal and inspection. Creative Agency: composable building, drawing, writing and abstract functional artifacts. Visitor: perceptible client presence, words and drawings, optional communication without physical control. Discovery and Invention: new materials, regions, knowledge, reusable reasoning, sandboxed virtual programs and approved capabilities. Society and Culture: independent minds, teaching, shared artifacts and emergent communities. More complex biology, mechanics and physical actuation are optional later research only when they unlock meaningful creative possibilities.

Explicitly deferred: detailed anatomy, nutrition, disease, permanent death and reproduction; realistic deep physics, advanced chemistry and exhaustive material parameters; arbitrary generated code, autonomous public publishing, payments, hardware actuation, large procedural universes and unrestricted external access. Preserve useful extension boundaries without implementing speculative complexity. Do not add a system merely for realism: require a concrete creative affordance, consistent simple laws and a measurable cost. The live universe has no god-mode intervention; experiments use isolated World Lab worlds.

**Open block-world questions.** The architecture review proposes full-download-only drift recovery and a single durable event for block and water edits. The draft keeps targeted repair and the roadmap’s separate Plan 4 and Plan 5 event contracts. Other review items include how a creature clears blocking scenery, how a dam splits a pool deterministically, and how an operator restores a save with its matching world bundle. These still need decisions in their owning plans. [Architecture second opinion](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/docs/superpowers/plans/2026-12-08-architecture-second-opinion.md)

**Other Genesis decisions.** The dedicated M2 MacBook Pro host and LAN-only observer boundary are settled. Operator pricing, monthly reset and budget thresholds, data retention, long-term memory retrieval and sensor mapping remain separate work. [Architecture appendix A.6](https://github.com/Neofox/symbios/blob/5eb33b2e09a6f8fa575cb9f899a96b36dd1e0374/docs/architecture.md#a6-open-decisions-consolidated)
