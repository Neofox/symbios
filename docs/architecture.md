# Symbios architecture

**Implementation status · 19 December 2026.** The installed island was [redesigned](adr/0023-island-redesign.md) for four seasons. It passed its gate on five climates, and Jérôme approved it on 19 December. On it the [workshop trip](superpowers/evidence/2026-12-15-w6/trip.md) demonstrated fourteen crafting chains from a fresh start. The verifier replayed 298 commands from spawn and all 68 saved intervals. The [viewer record](superpowers/evidence/2026-12-15-w6/viewer.md) follows the first kiln batch while the creature works elsewhere. This is a scripted test of the world.

**Earlier evidence.** On the [pre-W6 island](adr/0018-pre-w6.md) the scripted creature [harvested six ingredients](superpowers/evidence/2026-12-15-pre-w6/walk.md); on the redesigned island the same walk holds all six by tick 2,831. The [W5 ground comparison](reviews/2026-12-14-ground-comparison.md) found no measurable change under intact grass across five climates. A single dig extended local ponding by 19–29 days over three years. The world is complete through [W3.1](superpowers/plans/2026-12-12-world-3-1-foundation.md#final-review-and-verification). The [W4 implementation](superpowers/plans/2026-12-12-world-4-vegetation.md) is on `main`. Its ecological gate remains open after the [second basin trials](superpowers/plans/2026-12-12-world-4-calibration.md#freeze-2-basins). The [W4.1 study](reviews/2026-12-13-nutrients.md) revisits the same landscapes with bounded nutrient reserves. The [repository review](reviews/2026-12-13-repository-review.md) records the integrated safeguards, performance measurements and remaining risks. The numbered sections describe the Genesis target. For the current implementation, use the [world-first roadmap](superpowers/plans/2026-12-10-world-first.md), [contract guide](../contracts/README.md) and [decision records](adr/README.md). The bootstrap appendix records the original Wave 0A state.

Symbios is a persistent artificial-life platform inspired by Pino the Bird. A creature inhabits an evolving 3D world, develops goals and memories, writes a journal, and eventually invents tools, modifies its environment and interacts with physical devices. Its world continues running without a browser or human prompts. Real environmental measurements influence, but do not dictate, its ecology. The observer should be compelling enough to leave open as a live digital nature documentary.

## Direction: creative first (agreed 2026-12-09)

- **Purpose.** Symbios shows how an intelligence chooses to live and create, not whether it survives a demanding simulation. Building, drawing, writing, communication, exploration and rest come before survival or technological optimization. No creature has a scripted career, productivity target or survival challenge.
- **Simple laws.** Keep the voxel world abstract and understandable: a small set of composable, versioned laws and expressive primitives, not thousands of physical or biological parameters. A new mechanic must unlock a creative possibility, a meaningful environmental change or a useful observation. Complexity comes from combinations.
- **Forgiving bodies.** Biological maintenance is a lightweight background rhythm, mostly automatic. No detailed nutrition, anatomy, disease, genetics or permanent death in Genesis.
- **Nobody plays god.** The live world's history belongs to its natural systems and inhabitants. Humans are visitors: they may observe and later leave bounded words or drawings, but never move creatures, edit blocks, spawn resources, change time or laws, or assign goals. Operators do technical maintenance and versioned deployments only.
- **World Lab.** Experiments, parameter changes and accelerated runs happen in isolated headless worlds that run the real Go simulation, never in the live world.
- **Next milestone.** W4.1 retains trees under scarce nutrients. The W4 release still needs evidence of succession in the basin gap and validation on both landscapes. World Lab now exercises crafting alongside the ecological trials. The production mind scheduler waits for the world gates. See the [ecology direction](brainstorming/Symbios%20Universe%20Engine%20Ecology%20and%20World%20Lab.md) and [cognitive design](brainstorming/Symbios%20Cognitive%20Architecture%20and%20Emergent%20Intelligence.md).

This is the source specification for bootstrap and implementation agents. It supersedes the earlier all-TypeScript proposal. Implementation starts with a polished, integrated vertical slice rather than a full feature-complete platform.

# 1. Architecture decisions

| Area | Proposed default | Rationale |
| - | - | - |
| Authoritative simulation and runtime | Go | Deterministic headless execution, long-running process, simple deployment, efficient concurrency |
| Cognition worker | TypeScript / Node.js, official OpenAI SDK (`openai`) | Responses API, Structured Outputs, configurable models, rule fallback |
| Observer | React + TypeScript + Three.js / React Three Fiber | Browser-native 3D and excellent interactive UI |
| Graphics | WebGL2 baseline; evaluate WebGPU / TSL | Choose using an actual scene and device tests, not hype |
| Wire contracts | Versioned JSON Schema, OpenAPI for HTTP, generated Go/TS types | One language-neutral boundary, validated messages |
| State and history | PostgreSQL; Go owns authoritative writes | Transactions, checkpoints, event history, telemetry |
| Live transport | WebSocket for live entity updates; HTTP for snapshots and queries | Smooth movement, reconnection, inspectable history |
| IoT | MQTT / Mosquitto; ESP32 firmware in C++ | Real and synthetic sensors use the same ingress |
| Development | Go modules, pnpm workspaces, Docker Compose, CI | Small number of deployables; no distributed queue or Kubernetes |

Go is a design choice, not a performance requirement proven by benchmarking. Use the official OpenAI JavaScript/TypeScript SDK directly in the cognition worker, behind a small MindProvider interface. No Vercel AI SDK or additional agent framework is required for Genesis. Keep cognition separate from Go and do not duplicate intelligence logic across languages. The initial deployment is two backend processes plus the web UI, database and optional MQTT broker.

```mermaid
flowchart TD
  UI[Observer browser] <-->|HTTP and WebSocket| GO[Go authoritative runtime]
  GO <-->|Versioned observations and proposals| MIND[TypeScript cognition worker]
  MIND --> LLM[OpenAI Responses API]
  GO <--> DB[(PostgreSQL)]
  ESP[ESP32 and synthetic devices] --> MQTT[MQTT broker]
  MQTT --> GO
  GO --> CAP[Capability policy gateway]
  CAP -. future .-> BOX[Isolated workshop and actuators]
```

## Authority and dependency rules

- Go is the only authority for world state, biological needs, action acceptance and durable world events. It owns mind persistence through a narrow interface, validates proposed cognition changes and serializes accepted commands.

- The world package has no dependency on networking, databases, AI or renderer code. Use deterministic inputs, fixed steps, seeded PRNG, stable iteration order and explicit simulated time.

- The cognition worker consumes bounded observations and memory context; it proposes decisions, goals and memory/journal changes. It never directly writes world state, launches arbitrary processes or accesses host credentials.

- The browser is a read-only observer by default. It interpolates authoritative poses and visualizes semantic actions; no game state is simulated independently in React.

- Sensor ingest and capabilities do not bypass action validation. New tools and physical actuation are separate authorization domains.

- Avoid premature service decomposition, ECS frameworks and physics engines. Use small composable data components and explicit package boundaries. Choose libraries only after checking compatibility and licensing.

# 2. The living world

## What runs today

The Go runtime advances a block volume. The manifest supplies its extent, origin, clock, materials, climate, soil and vegetation. The installed island and smaller experimental layouts use the same laws. Navigation follows walkable surfaces in the volume, including vertically stacked supports. The browser renders a validated block download and subsequent edits.

The installed schedule uses 100 ms ticks. When all systems are due, weather runs first (every 3,000 ticks), then rain (5), soil (3,000), liquids (5), vegetation (3,000), resources (1), workshop (1) and actions (1). Rain enters field accounting once. Root zones, shallow groundwater, films and pools can exchange water. The liquid system settles exchanges and caps external inputs to the receiving body and ledger. Runoff can take an immediate drop below the starting contour. Otherwise it searches the connected flat. It ranks competing outlets by receiving surface height in world millimetres, breaking ties by bed coordinates (z, x, y). An existing pool counts at its water level. Weather and soil can advance without producing a block edit.

A finite pool spills only above the lowest counted outlet plus the material’s spill head. Water uses 125 mm on the installed island and 375 mm in the lab worlds. A land sheet, a finite body one layer deep whose cells were all air at the opening, has no spill head: it pours everything above its lowest lip's layer bottom ([ADR 0023](adr/0023-island-redesign.md#land-sheets-liquids-law-10)). During each liquid step, existing falls and pours onto dry ground draw on the same capacity. A dry outlet takes its whole-litre share of the available supply, subject to the remaining volume and capacity. Equal shares use the supply before earlier pours were debited. A later discovery can change the outlet count. Earlier transfers stand. A merged body inherits the capacity already used by both bodies, less what either sent the other in that step. A spring also tracks its own release against its inflow limit. These counters expire at the end of the step.

Each plant occupies a supporting block face, including its elevation. Named plants and adopted scenery keep their original identities. Recruits get new scenery IDs. Go samples the opening canopy and root zone, then allocates scarce water and nutrients separately in proportion to demand. Ties on fractional remainders rotate over stable owner IDs. Vegetation uses those grants once and checks occupancy again after liquids settle. Newly settled water affects exposure in the next interval.

Growth consumes productive time and reserves. Harvest and dispersal share a prepaid crop. Wind can carry viable seed to nearby soil. An empty bed needs a seed source, suitable conditions and space to establish. Withering and litter decay return nutrients, while harvesting and excavation export stock. A non-soil block that covers a soil bed leaves its stock at the bed until the bed is uncovered or its own soil is removed. Two exceptions: soil placed directly on the bed takes the stock with the new top of the soil column, and covering part of a multi-bed zone leaves the stock with the rest of the zone, so later covers of those beds depend on the order of the edits ([ADR 0016](adr/0016-w4-review-corrections.md)). The [calibration record](superpowers/plans/2026-12-12-world-4-calibration.md) defines the controlled comparisons and conservation checks.

Go generates layered rock and finite mineral veins at build time. The exported cells and subsequent edits are the stock. Dig and build require sight at admission, start and completion. A dig also keeps its admitted material and cost through completion. Plants spend their own crops. Only explicitly renewable resource nodes gain external stock, on the simulation clock before actions.

The [workshop step](adr/0020-workshop.md) visits due batches in station ID order. A completed load pays all inputs and leaves the job with the station. Readiness emits one event even when the creature is away. A separate collection names the exact load and leaves the job intact if the transfer fails. The live observer receives a station event and a full entity update after commit. Station jobs are outside the block fingerprint.

The live observer follows the runtime. Each creature sees weather in its own region and coarse conditions on visible ground and plants. The separate [World Lab viewer](wiki/lab.md) pairs private field samples with snapshots by experiment, epoch, tick and event cursor. It can pause and replay an isolated run. The recorded chart reader checks the run digest and cursor, then links biomass, abundance, richness and species shares to the selected tick. The installed creature acts through scripts. The standalone TypeScript worker can propose actions, and its production scheduler remains future work.

[W7 recordings](adr/0024-world-lab.md) bind the opening, commands, rain, laws, checkpoints and field history of one isolated trajectory. A fork verifies its parent through the cut and replays its edited future from its own inputs. Only the private viewer can request the selected runs' samples or map layers. The suite records the scientific outcome separately from evidence integrity and replay.

## Initial habitat

A compact, richly rendered island with an explorable woodland, pond or stream, garden, shelter, workshop and an observatory. Begin with a small original creature and no assigned career, mission or scripted personality arc. Basic traits may be configured, but interests and goals must emerge from experiences. Terrain and objects are data-driven and persist; the environment is not a fixed backdrop.

Genesis supports one creature and one habitat. Plants reproduce and compete through deterministic ecological rules. Creature reproduction, genetics, natural selection and additional inhabited worlds remain future work.

## World model

Entities have stable IDs and composable components: transform, visual asset ID, interactable/action affordances, inventory, resource quantity, growth, construction and creature body. World configuration defines terrain, nav grid, initial resources, rules, environment variables and asset manifests. Keep terrain coordinates and object bounds in shared scene data so art and simulation cannot disagree.

Use meters, a right-handed coordinate convention with Y up, and explicit units for angles and time; document asset origins, scales and coordinate conversion. Use the shared block volume for support, clearance and collision checks under [ADR 0012](adr/0012-block-world.md). Full rigid-body physics is not necessary for Genesis; adopt it later only for specific mechanics.

World systems: clock, navigation, metabolism, resources, ecology, environmental mapping, action lifecycle, inventory and bounded placement. Biological values are computed, never invented by the model.

## Clock and action lifecycle

Use a fixed authoritative step and a declared schedule per system. The biological step setting is one second on the installed island. Weather, soil and vegetation run every five simulated minutes. The browser renders independently. Headless runs can accelerate the same schedule. A slow provider must never block world ticks.

Commands are idempotent. A command carries an ID, creature ID, action kind, typed parameters, observation revision and expiry. The runtime validates current preconditions, permissions and target existence, then schedules work. States: requested → accepted → running → completed, failed or cancelled; invalid commands are rejected. Long actions have progress, bounded duration, interruption rules and explicit outcomes. Duplicate command IDs return the previous outcome without repeated side effects. Stale plans must be revalidated at execution.

Go handles all fifteen [action kinds](wiki/actions.md). `move_to` follows a route. `dig`, `build_block` and `clear` edit the world. `place` checks the entire rotated box for reach and sight before testing occupancy or support. `craft` uses the [installed recipes](wiki/recipes.md) by hand or at a station. A command can explicitly select one retained tool where allowed. Gathering from a multi-product plant requires an explicit item selection. Clearing divides its reserves between yield and litter, leaving independent buried seeds in place.

A `gather` can also draw a litre from a visible finite pool, respecting outstanding soil and evaporation claims. `plant` spends one seed and `water` transfers a carried litre to a bed. Sown and dispersed seeds share the same growth laws. `inspect` returns public details. `eat` and `drink` may be tried on anything held or in reach, and spend a real serving only of what is food. `rest`, `sleep` and `wait` advance with the world. Sleeping sets a flag while running. All four needs stay fixed. Journal writing and memory updates are cognition proposals. Record a world action as completed only when Go confirms its outcome.

## Perception and autonomy

The creature receives its bodily state, nearby observed entities, local conditions and supported actions. Go samples nearby water surfaces and checks sight lines to blocks, plants and scenery independently of rendering. Known places and recent events remain empty until the creature can track what it has learned. The workshop view contains local recipes and usable stations after checks for visibility, reach, ingredients, retained tools, light and capacity. Paid pickups appear separately, with the original load ID. A full pack can prevent collection without hiding that batch. The observer may inspect the entire island. The creature must discover it.

# 3. Protocol and persistence

## Freeze the language-neutral contract first

Maintain canonical JSON Schemas in `contracts/v1/` and OpenAPI for HTTP. Generate Go and TypeScript bindings reproducibly; CI rejects generation drift. Validate at runtime on both sides using fixtures for valid and invalid cases. Contract changes require architecture owner review, a compatibility check and a version/migration plan. Do not let parallel agents invent competing DTOs.

Required schemas: WorldManifest, Entity, CreatureBody, Observation, ActionDefinition, ActionCommand, ActionOutcome, WorldEvent, WorldSnapshot, EntityDelta, Goal, Memory, JournalEntry, DecisionRequest, DecisionProposal, SensorReading, DeviceStatus, EnvironmentMapping and CapabilityDefinition.

| Contract | Required semantics |
| - | - |
| WorldManifest | Protocol version, world ID, world rules and available action schemas |
| Observation | World ID, tick/revision, creature state, bounded visible entities, available actions, local environmental variables and relevant event refs |
| DecisionRequest | Unique request ID, observation, retrieved memory context, active goals, current budget and deadline |
| DecisionProposal | Request ID, typed candidate action or plan, goal/memory changes and brief inspectable rationale; no hidden reasoning trace |
| ActionOutcome | Command ID, lifecycle status, reason code, progress, applied revision and event references |
| WorldEvent | Durable monotonic sequence, simulation tick, wall time, world ID, actor/subject IDs, typed payload, correlation ID |
| WorldSnapshot | Schema/version, simulation time, revision, event cursor, entities, environment, relevant statuses |
| EntityDelta | Stream revision, base revision, changed entities/poses and removals; transient, not a durable event |
| SensorReading | Device/sensor ID, metric, value, unit, captured and received times, quality and optional sequence |

Specify integer timestamp units and finite numeric ranges. Establish stable ID formats, nullability, coordinate system, error codes, schema compatibility policy and example payloads in the foundation PR.

## Persistence and restart semantics

**Plant nutrition.** Roots request only what fits in free reserve. The [species bound](superpowers/specs/2026-12-13-world-4-1-nutrients.md) allows one peak day of uptake plus the cost of the largest single live crop. Existing products are prepaid. Each soil interval supplies the same fraction to stress and production using free reserves and new grants. Between integer draws a plant that requires nutrients needs either a reserve or soil stock left after every grant of that interval in its zone. Paid maintenance returns whole nutrient units from the free reserve to the local litter pool. The fractional remainder survives stage changes and restart. Soil receives the return through decay.

**Current recovery boundary.** [ADR 0014](adr/0014-complete-worlds.md) requires climate and soil for every world. [ADR 0015](adr/0015-vegetation.md) adds a required vegetation catalog and opening population, which may be empty. [ADR 0020](adr/0020-workshop.md) adds workshop jobs and an ordered list of deadlines derived from them. [ADR 0022](adr/0022-four-seasons.md) adds snow, ice and plant dormancy. [ADR 0023](adr/0023-island-redesign.md) adds baseflow and transpiration to the field ledger and each plant's transpiration carry. Start a fresh store after a change of bundle, laws, schedule or format, including between intermediate builds. [ADR 0027](adr/0027-animals.md) adds what each animal keeps to itself: its home, its goal, when it next chooses and its random stream. [ADR 0028](adr/0028-a-mind-outside-the-world.md) adds whether each creature's mind is connected. Recovery requires checkpoint 21 (19 sections, [ADR 0028](adr/0028-a-mind-outside-the-world.md#versions)), protocol 9.6.0, block format 3, the original bundle, the exact phase-zero schedule (weather 2, rain 3, soil 6, liquids 10, vegetation 5, resources 1, workshop 1, animals 1, minds 1, actions 11) and complete records including seed cohorts, stocks, fractional carries, the vegetation random stream and the admitted material of each pending dig. The file store and PostgreSQL keep the same binary checkpoint bytes. Restart restores the newest checkpoint, replays to the last durable tick and opens a new epoch. It rejects earlier formats and adds no time for the outage. The state hash remains independent of the storage encoding. Without a store selection or database URL the runtime uses memory. [Startup options](../README.md#quickstart)

The remaining storage requirements describe the Genesis target.

PostgreSQL stores world configuration, checkpoints, event log, accepted commands, creature identity, goals, memories, decisions, journal entries, telemetry, device metadata, capability definitions and usage ledger. Use migration tooling (e.g. SQL migrations and sqlc or a comparable reviewed Go DB layer). No dedicated vector database initially.

Store atomic checkpoints and semantic events, not every rendered frame. Commit durable semantic mutations, accepted/completed command records, event sequences and matching state/checkpoint data together; broadcast durable events only after commit. For continuous motion, persist periodic consistent checkpoints (initial target one second, benchmark and tune); restart resumes the last committed state, not an uncommitted rendered pose. Persist pending actions, dedupe IDs, RNG state and inference reservations. Use a single active runtime writer per world; prevent duplicate startup writers. Do not retroactively advance offline simulation by default.

On reconnect the browser requests a snapshot and resumes deltas from a compatible revision or requests a fresh snapshot on any gap. Durable timeline history uses its own event sequence cursor, independent of transient pose revisions. Avoid conflating the two streams. Include test cases for duplicate messages, out-of-order messages, interrupted actions and crashes around commits.

# 4. Cognition and memory

The creature has a mind with persistent identity, configurable traits, biological needs from Go, psychological drives, goals, beliefs, relationships and memory. It begins unnamed or with a temporary identifier and may propose its own name. Do not script its hobbies, beliefs or discoveries.

Separate cognition into three levels: deterministic survival/routine policy, deliberation with an inexpensive model, and occasional reflective reasoning with a more capable model. Movement, action duration and resource rules never require inference. Implement `OpenAIMindProvider` with the official `openai` npm package and Responses API, alongside `RuleBasedMindProvider` for offline operation and deterministic tests. Configure separate deliberation and reflection model IDs and reasoning effort settings; select eligible models by measured quality, latency and credit consumption. Use strict Structured Outputs derived from the canonical decision schema, validate again in Go, and handle refusals, incomplete responses and API errors explicitly. Symbios owns memory and context assembly; provider conversation state is not authoritative. See the [official SDK](https://github.com/openai/openai-node) and [Structured Outputs guide](https://developers.openai.com/api/docs/guides/structured-outputs?api-mode=responses). Psychological drives evolve using documented rules; identity changes are validated proposals. The mind should be able to continue pursuing a goal over days without re-prompting for each movement.

## Memory and journal

Use working context, episodic memory, semantic facts, spatial knowledge, procedural knowledge and autobiography as logical types (not six separate databases). Each record has source event IDs, creation time, importance, relevant entities and confidence/provenance where appropriate. Separate actual observations from hypotheses and generated reflections. Retrieve with bounded recency, importance and entity relevance; consider embeddings only after measuring retrieval shortcomings.

Goals include ID, motivation, priority, status, creation time, optional parent and completion criteria. Journal entries are authored expressions, not authoritative facts. On sleep or a meaningful milestone, reflect on experiences, consolidate memories, reconsider goals and optionally write a journal entry. Keep an inspectable distinction between observed events, model-generated hypotheses and confirmed outcomes. The creature need not journal at every decision.

## Scheduler and model safety

The Go scheduler tracks active actions and decides when to request cognition: completion, significant event, urgent need, blocked goal, or configurable idle threshold. Permit at most one outstanding deliberation per creature. A decision includes a request ID, deadline and revision; late responses may be rejected or revalidated. Retry with backoff and bounded attempts. When inference is unavailable, use the deterministic fallback without inventing successful decisions.

Jérôme reports receiving $100 in free OpenAI API credits monthly. Design Genesis around that allowance. Proposed defaults: $100 monthly maximum, $90 application stop threshold including outstanding reservations, and a $10 buffer for other API usage and billing uncertainty. Pace spending across the actual credit period (approximately $3/day for 30 days at the $90 threshold), with configurable reset date/time, remaining credit and pricing. Prioritize meaningful cognition rather than maximizing requests. Paid overage is not authorized; verify eligible models, credit expiry/reset and other project usage before unattended operation.

Use a durable usage ledger with atomic cost reservations, reconciliation against input/cached/output token usage including billed reasoning where applicable, bounded contexts and output, and a current price table. Disable automatic SDK retries or budget each attempt. Count timeout costs conservatively until reconciled. Never start a request if its estimated upper-bound cost plus outstanding reservations exceeds the budget. Prefer a dedicated project and reconcile against platform usage; the application cap is not a provider-enforced guarantee against all charges. Expose daily/monthly spend, remaining budget, usage by model/cognition mode and projected run rate in Admin. Exhausted budget triggers rule-based fallback. Keep credentials server-side; treat external content and sensor metadata as untrusted data. Log model, request ID, latency, token usage, outcome and short rationale, not private chain-of-thought or secrets.

# 5. The 3D experience

## Art direction and experience target

The 3D world is a core deliverable, not a placeholder dashboard. **Stonehearth by Radiant Entertainment is the primary visual reference** ([official screenshots and trailer](https://store.steampowered.com/app/253250/Stonehearth/)). Aim for a handcrafted voxel diorama: stepped grassy terrain with exposed earth and stone layers, chunky sculpted tree canopies, tiny expressive block-built creatures, detailed modular wooden buildings, furniture and tools, a warm natural palette, soft ambient shadows and readable silhouettes. Retain crisp voxel geometry and deliberate color variation rather than photorealism, noisy pixel textures, smooth generic low-poly art or undifferentiated cubes. The scene should be charming at a distance and rewarding in close-up. Use original assets and a distinct Symbios identity; do not copy Stonehearth characters, models, textures or UI.

The user should be able to leave it running as a living diorama, follow the creature seamlessly, watch it work or sleep, inspect the objects it made and discover what changed since yesterday. Default to a Stonehearth-inspired elevated orthographic or near-orthographic three-quarter camera with smooth rotation, zoom and pan. Allow close-up perspective views. A house hides the creature inside it: there is no roof or wall cutaway (Jérôme, 22 December 2026, [ADR 0025](adr/0025-buildings-ladders-pick-up.md)). Include an unobtrusive cinematic observer mode with auto-follow, manual orbit/pan/zoom, camera bookmarks and a clean fullscreen option. No player-control mechanics by default.

## Rendering and asset architecture

- Evaluate Three.js with React Three Fiber and, if useful, an imperative render subsystem. Maintain a renderer adapter and a stable entity-to-visual registry. Use WebGL2 as a dependable reference implementation; test WebGPU/TSL on target browsers before committing. The Three.js WebGPU renderer supports a WebGL2 fallback, but shader/postprocessing and library compatibility differ; the React Three Fiber v10 docs describe a beta migration. Avoid building on prerelease-only features without a documented decision and tested fallback.

- Author original voxel models using a consistent grid and palette; evaluate MagicaVoxel, Blockbench or a procedural voxel asset generator. Export optimized glTF/GLB meshes with vertex colors or palette textures and stylized matte materials. Use an asset manifest with version, dimensions, bounds, animation clips, attachment points, license and provenance. Keep editable voxel sources and optimized runtime exports separate. Merge hidden/adjacent coplanar faces as appropriate; do not instantiate one mesh per voxel. Validate nav geometry and collision footprints against simulation coordinates. Make modular asset definitions machine-readable for future creature-authored furniture and construction.

- **Terrain.** Each world defines its own block volume. Genesis Island uses 512 × 80 × 512 half-metre blocks in 16³ chunks, ground included. Creatures dig and build only through validated actions on simulation ticks. Materials are conserved.
  Water bodies have an integer level and volume, flat surfaces and falls at outlets. A body can spread, merge, split or disappear as the water budget changes.
  Viewers download the blocks from the backend and apply its numbered changes. They never generate, predict or edit world state, and they re-download when a fingerprint disagrees.
  Blocks are axis-aligned cubes with flat colour per face. Creatures, furniture, plants and fixtures stay fine-voxel models. Render each living owner once, including adopted props and recruits outside the original export. Block format 3 covers mutable scenery, public plants, frozen bodies and snow cover. Apply a vegetation batch in owner order and publish it only at a verified summary after the final part.
  The rules, byte encodings and fingerprints are in [ADR 0012](adr/0012-block-world.md). The design is in the [block world spec](superpowers/specs/2026-12-08-block-world-design.md).

- Lighting: warm stylized daylight, coherent ambient lighting, soft directional shadows and subtle ambient occlusion emphasizing voxel depth, smooth day/night transition, optional fog/clouds, exposure and tasteful post-processing. Water, foliage and atmosphere can animate visually without altering authoritative state. Bind light/weather cues to environment inputs with smoothing, not abrupt changes.

- Creature: rigged or procedurally articulated original voxel creature with distinctive silhouette, segmented block-built limbs and readable expressions, consistent scale, idle/walk/run/sleep/eat/drink/gather/work animations, action-driven transitions, head gaze, foot placement where practical, held-object attachment and subtle expression. Gracefully handle missing animations. No invented completed actions from cosmetic animation.

- Dynamic environment: render growing plants, depleted resources, placed objects, harvested items and day/night state from server data. Effects such as wind sway are cosmetic; persistence belongs to Go.

## Real-time rendering and performance

Transport snapshots plus compact entity deltas over WebSocket; keep an interpolation buffer (initial target 100–200 ms, tune using latency measurements). Use server ticks and timestamps; don't rerender React component trees for every pose. Smooth corrections without inventing actions and stop extrapolating when the connection goes stale. Reconcile on reconnect and show last-sync status. Animate from authoritative action phases/progress; distinguish idle and in-progress actions.

Use instancing for repeated vegetation/props, frustum culling, appropriate LOD, texture compression, mesh optimization, efficient shadows, lazy loading and adaptive resolution. Avoid allocating per frame. Expose render metrics (FPS, frame-time percentiles, draw calls, triangles, memory where measurable). Set a quality preset that targets 60 FPS at 1080p on Jérôme's M2 MacBook in a modern browser, with an adaptive 30 FPS fallback on slower devices; this is an acceptance target, not a measured guarantee. Test desktop Safari and Chromium, and basic responsive mobile observer access. Profile a 30-minute scene run for leaks and stutter.

## Art and renderer proof before broad implementation

Build a single visually complete Stonehearth-inspired voxel island slice with representative terrain, water, foliage, cabin, garden, creature rig and at least four convincing animation transitions (idle, walking, gathering, sleep), plus day/night lighting. Drive it with a recorded or synthetic contract-compatible world stream, not hardcoded UI state. Include camera controls and a small live activity HUD.

Capture day, night, close-up, and wide screenshots plus frame metrics. Present a palette, original representative voxel assets and a comparison with Stonehearth's visual language. Review visual quality with Jérôme before freezing art direction or expanding assets. If the prototype feels lifeless, improve the scene/animation rather than adding more backend features. This is an explicit milestone with human visual sign-off.

Renderer references: [Three.js WebGPU renderer manual](https://threejs.org/manual/pages/webgpurenderer), [React Three Fiber WebGPU overview](https://r3f.docs.pmnd.rs/next/webgpu/overview), [R3F v10 migration and compatibility](https://r3f.docs.pmnd.rs/next/migration/v10). Recheck current stable versions and support before locking dependencies.

# 6. Observer application

Use a restrained interface around the scene: World, Mind, Journal, Observatory, Timeline, Workshop (future), and Admin. World shows current activity, status and optional needs overlay; select entities for live details. Mind displays identity, goals, needs, brief decision rationale and source-linked memories. Journal shows creature-authored entries with timestamps. Observatory displays real readings, device health, historical charts and effective simulated variables. Timeline links durable events, commands, decisions and journal entries, with filters and object links. Admin is authenticated and separate from observation.

Add a 'since last visit' summary generated from actual events, not a fabricated narrative. Genesis need not store full visual replay frames, but event/tick references should enable future replay. Use a fixture stream for frontend development and screenshot regression tests. Provide reconnect, paused world, empty world, stale telemetry and model-offline states. Private sensor details, logs and human identifiers must not be public by default.

## API

HTTP endpoints: `/v1/worlds/:id/blocks` (gzip block world, optionally filtered by a comma-separated `chunks` list), `/v1/worlds/:id/snapshot`, `/v1/worlds/:id/events?after=`, `/v1/creatures/:id`, `/v1/creatures/:id/goals`, `/v1/creatures/:id/memories`, `/v1/creatures/:id/journal`, `/v1/devices`, `/v1/devices/:id/readings`, `/healthz`, `/readyz`; `/v1/worlds/:id/stream` WebSocket sends typed snapshot/delta/lifecycle messages and heartbeat. The UI should expose reconnection and version incompatibility clearly. Authenticated admin can pause/resume and set permitted simulation parameters; do not expose arbitrary world-state mutation APIs.

Local development defaults to loopback/private access. Public observer APIs, if introduced later, use redacted projections, rate limits and separate auth/access policies.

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

Later the creature can create virtual objects, write scripts, develop its own tools, maintain a separate GitHub workshop repository and exchange messages with the external world. Give it a genuine programming workshop with scoped APIs, not a shell on the host. Define capabilities by versioned ID, input/output schemas, effect class, allowed targets, quotas, approval requirements and auditable results. A creature may propose a tool; installation is a separate reviewed operation.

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
  internal/world/          # deterministic simulation
  internal/runtime/        # scheduler, action orchestration
  internal/store/          # PostgreSQL persistence
  internal/api/            # HTTP and live transport
  internal/telemetry/      # MQTT and environment mapping
  internal/capabilities/   # policy interfaces and registry
  apps/mind/               # TypeScript cognition worker
  apps/web/                # React UI and scene renderer
  worlds/island/           # initial world data, terrain, nav config
  assets/                  # source and runtime asset manifest
  firmware/esp32/           # optional PlatformIO firmware
  tests/integration/       # full-stack and failure tests
  infra/                   # Compose and broker config
  docs/                    # ADRs, protocol, art guide, runbook
  go.mod
  pnpm-workspace.yaml
```

The bootstrap agent may adjust paths and generation details if it records a rationale and keeps equivalent ownership. Go and TS build independently. The repo contains local copies of architecture/contracts after bootstrap; this Page remains the human planning reference. Never assume access to this Page in an external harness: copy/export the specification when necessary. Keep code and spec changes synchronized via reviewed ADRs.

# 10. Coding agent rollout

Jérôme has access to Claude Code with Fable 5.2 and Opus 5.5 as well as Astra and Sol. Use the former for architectural and artistic bootstrap where decisions are expensive to reverse, then hand well-bounded implementation tasks to Astra/Sol. These are proposed roles based on Jérôme's preference, not verified comparative model benchmarks. Exact harness/model availability must be checked by the person launching each task.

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

Work in independent Git worktrees. Assign exclusive paths; foundation owns shared schema edits and package configuration. Do not run concurrent agents on the same scene or contracts. Wave 1 may overlap only after the foundation, fixtures and interface decisions pass review. Keep 3D lead available for art/animation review; implementation agents should not degrade visual quality to simplify integration. Integration agent owns cross-cutting changes and merges.

## Bootstrap prompt for Fable 5.2

```codex-prompt
Act as lead architect for Symbios. Read this entire Page. Build only Wave 0A: a Go authoritative runtime foundation and TypeScript web/cognition workspace, canonical cross-language schemas, generated bindings, typed fixtures, test infrastructure, package boundaries, ADRs and AGENTS.md. Establish coordinate conventions, action/state semantics, durable event vs transient delta protocol, ownership, security and a small executable smoke test. Coordinate contract examples with the 3D lead, including voxel asset grid, construction bounds and scene transforms. Establish OpenAI SDK adapter boundaries and a durable credit-aware usage ledger for the $100 monthly allowance. Do not implement all simulation or cognition features yet. Record trade-offs, package versions and open decisions. Provide exact build/test commands and a task breakdown with non-overlapping paths. Copy the finalized architecture into docs/architecture.md once repo access exists. Do not claim tests passed unless run. Commit only the foundation and request review before parallel implementation.
```

## 3D bootstrap prompt for Opus 5.5

```codex-prompt
Act as creative director and senior real-time graphics engineer for Symbios. Read this Page, especially sections 2, 3, 5 and 6. Use Stonehearth as the primary art reference: handcrafted voxel forms, stepped terrain, layered materials, chunky foliage, modular buildings, warm lighting, original expressive block-built creatures and an elevated three-quarter camera. Produce a visually exceptional, small living island and expressive original creature, driven by shared synthetic/recorded world snapshots and action events. Establish a consistent voxel grid, palette, editable asset sources, optimized GLB pipeline, modular construction assets, roof cutaways, camera and animation architecture, day/night lighting, water and vegetation. Do not create one mesh per voxel or copy game assets; voxel appearance does not mandate a destructible voxel engine. Compare stable WebGL2 vs WebGPU/TSL where relevant and document the trade-off; prioritize compatibility and visual quality. Target smooth desktop rendering, capture day/night/close-up screenshots, report measured frame times and test reconnection/pose interpolation. Keep simulation logic out of the renderer. Coordinate scene geometry and schema with the foundation agent. Own the scene and asset pipeline; do not implement backend cognition. Request Jérôme's visual approval before expanding the world.
```

## Implementation handoff template for Astra and Sol

```text
Read the approved architecture, AGENTS.md, ADRs, schemas and fixture tests. Implement only the assigned package and acceptance criteria. Work in a dedicated worktree. Do not modify shared contracts, root config or another agent's package without coordinating with the foundation owner. Use the provided mock/fixture boundaries. Add deterministic tests, integration tests where relevant, validation and failure handling. Run lint, type checks and tests; report commands and actual results. Document known limits, changes and any contract issue. No deferred feature expansion, unrestricted tools or placeholder claims of completion. Submit focused commits for review.
```

# 11. Genesis acceptance criteria

- [ ] One original animated creature explores a visually approved 3D island, and its actions and state reflect the Go server.

- [ ] Close all browsers; headless simulation continues. Reconnect and recover a consistent snapshot after a revision gap.

- [ ] Restart runtime mid-action; restore the latest committed tick, pending action, identity, goals, memory and inventory without duplicate resource consumption.

- [ ] Same seed, recorded external input sequence and scripted decisions yield equivalent state and semantic event history in headless tests.

- [ ] Invalid, expired and duplicate commands are handled safely; two competing commands cannot corrupt state.

- [ ] Stop or slow the cognition worker; the world still progresses with bounded rule-based behavior. Stale model replies and exhausted budgets are handled predictably. Test the OpenAI Responses adapter with mocked success, refusal, timeout, invalid output and reported usage. Verify monthly reservations, rollover, reconciliation and fallback with no further calls after the application cap.

- [ ] A self-generated goal can persist across multiple actions/restarts; journal entries and memory provenance are inspectable. No scripted career needed.

- [ ] Synthetic sensor flows into charts and effective environment; one authenticated real ESP32 reading works when hardware is available. Stale sensor falls back smoothly.

- [ ] Original Stonehearth-inspired voxel render demo passes visual review; report actual FPS/frame times, browser compatibility, asset size and 30-minute stability. Target 60 FPS on M2 desktop at 1080p, adaptive fallback.

- [ ] End-to-end local setup is documented and reproducible with Docker Compose; migrations, tests, health checks and secret handling work.

- [ ] No public sensitive telemetry, arbitrary execution, unrestricted GitHub credentials or hardware actuation in Genesis.

## First seven-day experiment

After automated tests and a short supervised run, let the creature live for seven days. Track budget, decision rate, action success/rejection, stalled goals, repeated action loops, meaningful changes, journal provenance, restart recovery, sensor outages and visual experience. Qualitatively assess whether its history is coherent and goals persist rather than constantly being replaced. This is an experiment, not a claim that the creature is sentient or that long-term interesting behavior is guaranteed.

# 12. Roadmap and open decisions

**World-first sequence.** [The phase ledger](superpowers/plans/2026-12-10-world-first.md#8-ledger) records W0–W7, complete on 21 December 2026. W4 closed with its gate narrowed to the installed island. The creature and mind phase follows; its scope is not decided yet. Creature reproduction and the broader evolution work remain deferred. The longer-term goals and original bootstrap questions follow.

Genesis: single creature, beautiful island, persistence, cognition, journal, observation and read-only telemetry. Discovery: richer flora/fauna, new locations, more construction and experiments. Invention: sandboxed programming, workshop repo, tool creation and approved capability promotion. Symbiosis: safe physical actuation, real plants and distributed devices. Society: multiple minds and shared knowledge. Evolution: independent ecological and genetic processes and additional worlds.

Explicitly deferred: arbitrary generated code, autonomous public publishing, payments, hardware control, multiplayer, advanced physics, large procedural universes and creature reproduction. Preserve extension points but avoid implementing them speculatively.

Original bootstrap questions (see the [ADRs](adr/README.md) for decisions): exact stable renderer/library versions; WebGL2 versus WebGPU path; creature species, voxel scale, palette and original asset designs within the Stonehearth-inspired direction; whether to host runtime on a Mac/mini-PC or elsewhere; eligible OpenAI deliberation/reflection models, verified credit terms, reset date, pricing and final budget thresholds; SQL tooling; long-term memory retrieval; mapping from bedroom sensor data; public/private observer boundary. No need to purchase hardware or select a hosting vendor before the vertical slice. Obtain Jérôme's approval on visual direction and budget before committing those decisions.

<!-- BEGIN WAVE 0A AMENDMENTS: added by the foundation bootstrap. Everything above this line is the original Page, copied verbatim. -->

# Appendix A. Wave 0A amendments (foundation bootstrap, December 2026)

This appendix records how Wave 0A made the specification above concrete, and where it deviates. The ADRs in `docs/adr/` hold the rationale. Where this appendix and the text above disagree, this appendix reflects the code. Changes to either go through an ADR.

**Execution note:** §10 assigns Wave 0A to Fable 5.2. This foundation was produced in Claude Code by **Opus 5.5**. The Wave 0 review froze protocol 1.0.0, including the island grid and asset conventions. [ADR 0003](adr/0003-coordinates-units-time-ids.md)

## A.1 Repository layout as built

The §9 layout is kept, with these additions and changes:

| Path | Purpose |
| - | - |
| `generated/go/contracts/` | Generated Go bindings and embedded schema copies (the `generated/go/` of §9). |
| `packages/contracts/` | `@symbios/contracts`: generated TS types, Ajv validators, typed fixtures, the `StreamTracker` reference consumer. |
| `tools/contractgen/` | In-repo generator and subset lint (ADR 0002). |
| `contracts/v1/openapi/*.openapi.json` | OpenAPI 3.1 written as JSON, not YAML, so no YAML dependency is needed. A drift test checks it against the Go router. |
| `internal/budget/` | Credit-aware usage ledger (ADR 0007). A new package, not in §9. |
| `config/pricing.example.json` | Synthetic, unverified price table. The real `config/pricing.json` is gitignored operator config. |
| `scripts/smoke.sh`, `tools/smokecheck/`, `apps/web/scripts/smoke-check.ts` | The executable smoke test. |
| `apps/web/` | Observer protocol client in Wave 0A. Wave 0B added the Three.js WebGL2 renderer and voxel asset pipeline. |

Wave 0B added `assets/` and `apps/web/src/scene/`. Firmware belongs to Wave 1F and full-stack integration tests to Wave 2.

## A.2 Contracts

- All 19 required schemas exist in `contracts/v1/`, each with valid and invalid fixtures.
- **Added contracts:**
  - `StreamMessage`, `ClientMessage` (the stream);
  - `ApiError` (every error body);
  - `EventPage` (event backfill);
  - `DecisionResult` (`DecisionProposal` | `DecisionFailure`);
  - `DecisionDraft` (the strict Structured Outputs form);
  - `AssetManifest`;
  - `BudgetStatus`;
  - `Environment` and related telemetry types.
- Wave 0A froze exact-match protocol version `1.0.0`. The current runtime, mind and observer require `9.6.0`. [Compatibility policy](../contracts/README.md#compatibility-policy)
- **Cursor model (ADR 0005):**
  - `epoch` is the process instance;
  - `revision` is the transient projection version, valid within an epoch;
  - `seq` / `eventCursor` is the gapless durable event sequence.
  - The §3 "observation revision" is the simulation `tick`.

## A.3 Conventions (ADR 0003)

- **Space:** meters; right-handed, +Y up, +X east, −Z north. Yaw in radians, with 0 facing +Z (the glTF forward). `QuarterTurns` for grid placement. Asset pivot at the bottom-center of the footprint.
- **Time and money:** integer milliseconds everywhere; money in integer microdollars.
- **IDs:** prefixed (`wld_ ent_ cmd_ req_ rsv_ gol_ mem_ jrn_ dev_ cap_ ep_`).
- **Island grid.** The volume is 512 × 80 × 512 blocks at 0.5 m, from (−128, −8, −128) m. Asset voxels are 1/16 m. Construction fits inside the inclusive block box (16, 1, 16) through (495, 63, 495). See [ADR 0012](adr/0012-block-world.md#grid).

## A.4 Implemented in 0A (foundation only)

- Go:
  - world core: fixed step, PCG, state hash, checkpoint v1, lifecycle state machine, command book;
  - runtime loop skeleton with an epoch, an in-memory event log and snapshot projection;
  - observer API: health, readiness, snapshot, events, admin budget;
  - Postgres: migration runner, single-writer lock, budget store;
  - capability policy invariants.
- TypeScript:
  - contracts package and stream tracker;
  - mind with rule-based and OpenAI providers, mocked, behind `ResponsesClient`, plus its HTTP server;
  - observer protocol client.
- **Not implemented, by design:**
  - simulation systems (1A);
  - ~~durable event log and checkpoints (1B)~~. **Completed in W1** on 2026-12-11 with per-tick commits to PostgreSQL or the file store, the multi-rate kernel and replay into a new epoch ([ADR 0008](adr/0008-persistence-and-migrations.md#amended-2026-12-11-w1-the-durable-world-log)). W1 introduced checkpoint 8. The current format is [16](adr/0020-workshop.md).
  - the scheduler and WebSocket stream (1D);
  - the renderer (0B);
  - panels (1E);
  - MQTT (1F).

## A.5 Deviations and refinements

- **Toolchain:** pnpm 12 (not aube), TypeScript 7 (native `tsc`), Node 26 running `.ts` directly through type stripping, Go 1.27 with `encoding/json/v2`, which is behind a default-on experiment (ADR 0010).
- **Docker:** Compose currently provides Postgres only. Full-stack images are Wave 2.
- **Grant sizing:** the mind refuses a grant whose input cap is below a byte-count upper bound of the prompt. The scheduler (1D) must size grants from the serialized request (ADR 0006).
- **Strict output schema:** the schema sent to OpenAI is a dedicated flat contract (`decision-draft.schema.json`) and not the canonical proposal. Strict mode needs all-required, nullable fields and no `oneOf`.

## A.6 Open decisions (consolidated)

| Decision | Owner | ADR |
| - | - | - |
| Shared terrain and outdoor obstacles agreed. ~~Cabin entry~~: the cabin is gone, and the creature walks into a cottage of blocks. **Decided** once ADR 0025 is accepted | 1A + 3D lead | [0011](adr/0011-shared-island-terrain.md), [0025](adr/0025-buildings-ladders-pick-up.md) |
| ~~Models and efforts~~: **decided**: Terra 6.2 `low` (deliberation), Sol 6.2 `high` (reflection); Terra API ID to confirm | Jérôme | 0006 |
| Output caps per mode; verified prices; credit reset date and time zone; final thresholds; per-mode budget share | Jérôme (operator) + 1D | 0006, 0007 |
| Tokenizer-based input estimate vs byte bound | 1C/1D | 0006 |
| ~~sqlc vs hand-written pgx~~: **decided**: hand-written pgx (W1 D9). World log retention **decided**: events never pruned, newest 3 checkpoints per world (W1). Telemetry retention and long-run sizing stay open. | 1B | [0008](adr/0008-persistence-and-migrations.md#amended-2026-12-11-w1-the-durable-world-log) |
| WebSocket library (`coder/websocket` proposed); delta coalescing rate; heartbeat interval | 1D | 0005 |
| A validated `supersedesCommandId` cancels an interruptible walk atomically during admission. | 1A | [0004](adr/0004-action-lifecycle-and-determinism.md) |
| ~~Public observer boundary~~: **decided**: LAN-only for Genesis; public access is a future feature that needs an ADR | Jérôme | 0009 |
| ~~Host~~: **decided**: dedicated MacBook Pro M2 (darwin/arm64) running 24/7, sleep disabled | Jérôme | 0001 |

<!-- END WAVE 0A AMENDMENTS -->
