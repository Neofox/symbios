**Design direction agreed 8 December 2026 · Creative-first scope clarified 9 December · Proposed next initiative after block-world completion.** Symbios should become a persistent universe with its own discoverable laws of nature. Extract an extensible, deterministic simulation architecture, then make the island ecologically alive before depending on intelligent inhabitants.

Companion to the [Core Architecture and Agent Implementation Plan](https://chatgpt.com/space/page_b5cb10b6662c8191ace1fe13df5bfffd) and [Cognitive Architecture and Emergent Intelligence](https://chatgpt.com/space/page_b207396a635c8191a8285293fc0de08b). This direction does not supersede the approved block-world roadmap. The next initiative can start on 9 December 2026 if the block-world integration and review gates are met.

> [!CALLOUT] 🌍
>
> **Simulate laws, not features.** The cognitive engine lets inhabitants invent new ways of thinking. The universe engine should let them invent new ways of acting. A world without intelligent creatures should still have a history and be worth observing.

# 1. Vision and design principles

Symbios is a persistent, creative voxel universe inspired by Pino the Bird. Its matter, weather, ecology and inhabitants evolve independently. The goal is to give inhabitants freedom to live as they choose, invent, communicate and make original things, not to simulate every detail of real physics or biology.

**Simplicity is a hard design constraint.** Keep the world abstract, recognizable and voxel-based. Prefer a few meaningful properties, simple consistent laws and expressive primitives that combine in many ways. Do not introduce thousands of parameters or systems for realism alone. Every new mechanic should unlock a concrete creative or expressive possibility, meaningful environmental change or a useful observation. Survival is a forgiving, mostly automatic background rhythm, not the driving challenge. Nature and the creatures evolve the live world; humans are visitors. Experimental changes are restricted to isolated World Lab instances.

- The world runs independently of cognition, viewers, inference providers and external devices.

- Natural laws are consistent, composable, measurable and versioned. They need not be identical to Earth's laws. Use the simplest abstraction that enables meaningful discovery; complexity should arise from combinations, not parameter count.

- Creativity emerges from primitive operations and interacting systems, not an exhaustive library of hardcoded features. Prioritize construction, art, writing, communication, interactive artifacts and free choice over survival and technological optimization.

- Matter, water, energy and information have explicit state, provenance and constraints. Predictions and outcomes remain distinct.

- Geography, artifacts, organisms, histories and creature knowledge survive world expansion and compatible engine upgrades.

- Preserve deterministic authoritative execution, bounded computation and headless testing. Avoid atom-level simulation and unnecessary service decomposition. Do not require realistic thermodynamics, detailed anatomy, disease, genetics or exhaustive material simulation.

Example: do not implement an irrigation feature that directly boosts crop growth. Let a creature dig a channel, water move according to terrain and hydraulic rules, soil absorb water and plants respond to moisture. Irrigation emerges from interacting laws.

```mermaid
flowchart LR
  D[Editable terrain] --> W[Water flows through channels]
  R[Rain and reservoirs] --> W
  W --> S[Soil absorbs moisture]
  S --> P[Plants respond to moisture]
  P --> I[Emergent irrigation]
```

# 2. Engine separation and deployment

Separate the general simulation engine from a particular universe, intelligent inhabitants and rendering. Prefer a modular Go library and existing deployment initially. Independent architectural systems need not be separate processes, services or repositories. Retain Three.js as a read-only observer. Do not introduce Unity, Godot or a general-purpose physics engine unless a measured requirement justifies it. Engine separation enables extension without implying that every possible natural system must be implemented. Only extract abstractions justified by real systems.

| Layer | Responsibility |
| - | - |
| Simulation kernel | Clock, deterministic scheduling, entity/field access, ordering and simulation events. |
| Natural systems | Space, materials, mechanics, fluids, climate, ecology and later energy. |
| Universe definition | Seed, geography, materials, species, enabled laws, parameters, versions and initial conditions. |
| Runtime and persistence | Authoritative writer, lifecycle, checkpoints, commands, storage and network interfaces. |
| Cognitive engine | Independent minds, observations, reasoning, intentions and skills. No direct world writes. |
| Capability gateway | Authorized human, internet and physical-device interactions. |
| Observer and World Lab | Rendering, experiment management, visualization, replay and diagnostics. No independent simulation truth. |

The same simulation should support an empty world, flora and fauna, deterministic scripted actors, autonomous creatures and eventually different universe configurations. The world package remains independent of networking, databases, rendering and AI. A creature is an entity with a body and permitted interactions; its mind is external to natural-law simulation. Bodies remain abstract voxel entities with a small set of capabilities and forgiving energy/rest needs. No detailed physiological simulation or permanent death is required in Genesis.

```mermaid
flowchart TD
  U[Versioned universe definition] --> K[Go simulation kernel]
  K <--> S[Composable natural systems]
  K <--> R[Authoritative runtime]
  R <--> DB[(Checkpoints and durable events)]
  R <-->|Observations and validated commands| C[Cognitive engine or scripted actors]
  R --> O[Three.js observer]
  L[World Lab] <-->|Experiment and read APIs| R
  R --> G[Capability gateway]
  G --> E[Humans, internet and IoT]
```

# 3. The next refactor after block-world integration

The parent Page describes a 256 m × 256 m island with 0.5 m cells, 512 × 80 × 512 blocks (20,971,520 cells), 16³ chunks, deterministic Go runtime, 10 Hz movement and configurable 1 Hz biological/ecological updates. The eight-plan block-world initiative introduces editable terrain, validated digging/building, water flow, editable buildings, lighting and integration/recovery tests. Preserve the completed baseline rather than replacing it.

Before implementation, audit the actual branch and package boundaries; the parent Page's status may lag the repository. Record commit, tests, checkpoint schema, material encoding, navigation/water semantics, wire version and performance baseline. Do not assume completion because a target date has passed.

| Step | Proposed deliverable and gate |
| - | - |
| 0 · Close block-world | Verify integration, visual approval and merge decision; capture headless and observer baselines. |
| 1 · Audit | Map tick, dependencies, mutation ownership, events, persistence and hardcoded bounds/material assumptions. Find seams, not a blanket rewrite. |
| 2 · Extract kernel | Explicit clock, system registry, deterministic ordering and mutation boundaries. Wrap existing systems without behavior changes. |
| 3 · Prove compatibility | Compare scripted before/after runs and recorded inputs; verify save restoration and viewer recovery. |
| 4 · Universe configuration | Versioned laws, materials, time parameters, rates and validated initial conditions. Keep the island loadable. |
| 5 · Lab harness | Headless run/step/pause/accelerate, seeded experiments, hashes and metrics. Expose a minimal World Lab. |
| 6 · Genesis Ecology | First celestial → climate → rain → water/soil → plant-response slice. |

Do not casually change material order, chunk encoding, protocol or stored schemas. Follow existing ADRs and golden fixtures; review any breaking change and its migration strategy explicitly. Keep the refactor separate from active block-world implementation.

# 4. Simulation kernel and multi-rate systems

Use one authoritative integer simulation tick/time representation with documented units. Separate simulation, wall and rendering time and acceleration. Maintain existing movement rate initially. Slower systems run at explicit simulation-time intervals or deterministic dirty-region events; nothing depends on browser frames or inference latency. Use only the distinct update rates and state fields that real systems need; avoid a general framework for speculative phenomena.

| System | Illustrative cadence, to benchmark |
| - | - |
| Movement and action lifecycle | Existing 10 Hz step |
| Water and active mechanics | Bounded substeps or dirty-region updates |
| Celestial position and light | Periodic sampling or evaluation from time |
| Weather and climate | Coarser persistent spatial and temporal steps |
| Soil and environmental fields | Active regions and periodic diffusion/infiltration |
| Vegetation and growth | Slower periodic or event-driven updates |
| Decomposition and populations | Slow updates or scheduled stage transitions |

Each system declares cadence, phase/order, read/write sets, dependencies, required state and emitted events. Cyclic interactions require explicit staged snapshots, bounded substeps or lagged coupling. Resolve conflicts in deterministic order, not goroutine completion order. Parallel computation is permitted only with reproducible reductions.

```go
// Conceptual; adapt to existing Go implementation.
type System interface {
    Descriptor() SystemDescriptor
    Step(ctx StepContext, state ReadView) (MutationBatch, error)
}
type SystemDescriptor struct {
    ID        SystemID
    Version   uint32
    Every     TickInterval
    DependsOn []SystemID
    Reads     []ComponentID
    Writes    []ComponentID
}
```

The kernel controls scheduling, visible snapshots and validated canonical commits. Runtime-owned transactions persist durable mutations where required. Keep transient projections separate from durable events. Avoid an event bus permitting hidden nondeterministic writes. Use stable iteration order, scoped seeded randomness and explicit numeric conventions.

Checkpoints capture clock, RNG, system phases/next-due ticks, universe/law versions, pending actions, active fields and durable cursor. Acceleration runs the same rules on the same simulated timeline; lower rendering or broadcast frequency must not change outcomes. No automatic offline catch-up unless an explicit future policy defines it.

# 5. Versioned universe definitions and fictional laws

Symbios has its own discoverable natural laws. Familiar gravity, light, water and plants provide intuitive foundations, but the LLM's Earth knowledge is a hypothesis, not authoritative truth. Novel materials and interactions make experimentation necessary. Laws must be consistent, bounded and testable, not arbitrary exceptions. Prefer a handful of abstract properties over Earth-like formulas or elaborate unit conversions; the world should be legible enough for a creature to experiment and create with minimal reasoning overhead.

Definitions specify stable IDs, seed, spatial reference, calendar, system versions, materials, species, starting conditions and typed parameters. The engine implements and validates law primitives; configuration composes and parametrizes them. Later a reviewed restricted rule language could expand expressivity. Never execute unrestricted configuration code.

```yaml
# Illustrative, not an approved schema or settings.
universe:
  id: genesis
  schema_version: 1
  seed: 4201
  calendar:
    simulated_hours_per_day: 24
    days_per_year: 60
    axial_tilt_deg: 25
  run_profile:
    real_hours_per_simulated_day: 12
  laws:
    - id: gravity
      version: 1
      parameters: { acceleration_m_s2: 7.2 }
    - id: moisture_diffusion
      version: 1
    - id: solar_energy_storage
      version: 1
  systems:
    - celestial
    - climate
    - hydrology
    - soil
    - vegetation
```

Separate intrinsic calendar from runtime speed. At 12 real hours per simulated day, a 60-day year lasts 30 real days. Acceleration changes execution speed, not the calendar or laws. Define units, valid ranges, serialization and numeric behavior before freezing schemas.

Existing worlds pin law versions and parameters so their histories remain meaningful. Technical upgrades and necessary migrations are reviewed, versioned and recorded; do not expose live-world controls for visitors or operators to arbitrarily change the laws, spawn resources or reshape terrain. New world content and capabilities should be introduced through consistent simulation-driven discovery and evolution wherever possible, not ongoing god-mode interventions. Alternative laws and scenarios belong in isolated experiment worlds. Store definitions or migration metadata needed for restore/replay; never reuse retired IDs.

Creatures see evidence and permitted affordances, not hidden formulas or the full law registry. Operator and laboratory data must not leak through observations, tool descriptions or validation errors. Discovery never grants authority to modify laws.

# 6. Genesis Ecology before intelligent life

Prioritize independent environmental and ecological development once the kernel is stable. Vegetation, water, weather and resource cycles continue without cognition. Genesis Ecology is a proposed milestone before full Genesis cognition, not a requirement to delay independent cognition prototyping. Keep the first ecology deliberately lightweight and visually interesting: sunlight, a day/night cycle, seasons, rain, water, plant growth and simple replenishment. Ensure ordinary materials and food/rest opportunities remain easy enough that a creature can focus on creativity instead of recurrent scarcity.

Couple systems incrementally: first prove an auditable one-way pipeline; then introduce feedback such as plant water uptake, evapotranspiration, decomposition and soil/atmospheric effects. Account for each transfer. Renderer effects are projections of authoritative state, never the cause of ecological change.

```mermaid
flowchart TD
  A[Celestial clock and solar input] --> B[Regional climate and weather]
  A --> E[Light and heat exposure]
  B --> R[Rain, wind and temperature]
  R --> H[Surface water and soil moisture]
  E --> H
  E --> V[Vegetation growth]
  H --> V
  V --> N[Biomass, seeds and nutrients]
  N --> V
  V --> H
  H --> B
```

## 6.1 Celestial system and calendar

Define sun position, day/night, year length, seasonal variation, solar intensity and optional axial tilt/latitude or fictional equivalents. A deterministic astronomical approximation or periodic forcing is sufficient initially; moons, tides and orbital dynamics can wait. Separate actual solar forcing from sky color and visual animation.

Seasons are recurring conditions produced by calendar and climate, not four hardcoded visual themes. Spring-like conditions may favor germination, warm periods evaporation and growth, cool periods seed dispersal or dormancy. Responses depend on species and environmental conditions. Symbios need not have exactly four seasons.

## 6.2 Climate and weather

Climate describes long-term patterns; weather is evolving state. Start with seeded deterministic weather, regional temperature, humidity, precipitation and wind conditioned on celestial forcing. Persist weather state and RNG so storms do not reroll on restart. Later allow spatial variation by altitude, exposure, water bodies and vegetation.

Rain, snow, fog and wind have actual effects where corresponding systems exist. Prioritize rain, light and temperature before snow/ice or atmospheric circulation. Cloud cover can affect surface light. Avoid pure random visual flicker.

## 6.3 Hydrology and soil

Build on block-world water. Rain adds accounted water; terrain guides runoff; soil absorbs or releases water; evaporation removes surface/soil water; plants consume it; saturation can cause pooling or flooding. Track sources, sinks and transfers. Document whether a simplified atmosphere is a reservoir or external boundary. Do not create or delete water for visual effects.

Use coarse/sparse fields separate from solid occupancy where useful: soil moisture, temperature, nutrients, light, water depth and later wind. Specify sampling, interpolation, terrain/material coupling, boundaries and cadence. Roots draw from relevant cells; shade or roofing can reduce exposure.

## 6.4 Vegetation and resource cycles

Represent species through data-driven stages, requirements, resource demands, growth, reproduction, dispersal and death. Start with a few plants and one observable complete lifecycle: seeds germinate under suitable conditions, plants consume resources and grow, mature plants produce seeds and dead biomass decomposes. Replace purely timer-based resource respawn progressively.

A few meaningful growth conditions and species differences are enough initially. Nutrients, competition, succession, pollination, fauna, food chains and genetic variation are optional extensions only if they materially improve expressive opportunities or the living scenery. Keep vegetation behavior discoverable but avoid a complex agriculture or survival-management game. Ecological fluctuations may create interesting projects or visual changes without making normal creature life precarious.

# 7. Universal material system

Materials should have a small set of versioned, composable properties consumed by actual systems, rather than rigid item categories or exhaustive physical constants. Start with color/appearance, shape, basic placement/support, permeability or light transmission where useful. Add a simple property only when it enables a meaningful creative interaction. The property groups below are optional future directions, not a required simulation checklist.

| Property group | Future affordances |
| - | - |
| Density, buoyancy, mass | Floating structures, transport, balances |
| Hardness, strength, friction, elasticity | Tools, structures, joints and mechanisms |
| Porosity, permeability, moisture storage | Soil, containers, irrigation and filters |
| Heat capacity, conductivity, phase changes | Cooking, kilns and material processing |
| Energy absorption, storage, conversion | Machines and illumination |
| Optical, electrical and signal properties | Windows, sensors and circuits |

Define units, constraints and consuming systems. Account for matter/energy transfers, products and losses within the chosen abstraction. Separate cosmetic rendering properties from physical ones. New materials must not silently reorder wire palettes or corrupt fingerprints.

## Illustrative fictional materials

| Material | Proposed behavior |
| - | - |
| Solite | Stores bounded solar energy and releases it slowly in darkness. |
| Aquarite | Absorbs moisture and releases it under compression. |
| Levium | Changes buoyancy when heated, under a bounded fictional law. |
| Lumen moss | Accumulates environmental energy and emits light during decomposition. |

These examples are not approved material definitions. Specify capacity, rates, transfer accounting and measurable conditions before implementing them. Implement properties rather than intended applications; inhabitants may invent uses we did not anticipate.

# 8. Composable objects and freeform crafting

Fixed recipes bootstrap the world but limit technological invention. Eventually objects are assemblies of materials, geometry and connections with emergent functionality. A creature can shape stone, attach it to a handle, test its usefulness and name the artifact without the engine recognizing a special hammer type. The engine computes supported effects; LLM claims cannot grant functionality. Prioritize expressive construction and decoration, drawing surfaces, writing and simple object assemblies ahead of detailed physical modeling. Allow a creature to name and explain an artifact even if it has no utility.

Retain coarse world voxels for terrain, buildings and infrastructure. Later introduce local finer-resolution object geometry or bounded component assemblies with transforms, mass, material composition, connection graphs and collision/occupancy representation. Do not globally subdivide 21 million cells. Review extensibility of entity identity, inventory and placement now; implementation can wait.

Provide generalized primitives progressively: move, climb, swim, inspect, gather, dig, cut, shape, carry, place, attach, detach, rotate, bind, apply force, heat, cool, mix, separate, measure, write, read, draw, speak and program. Operations have typed inputs, observable affordances, reach, time, resource costs and validated outcomes.

Support bounded blueprints and multi-action plans through ordinary authoritative checks. A house should not require a separate expensive inference call for every block. Preserve partial progress, interruptions, idempotency, per-step reach and inventory accounting. A blueprint is not a privileged bulk write.

# 9. Interacting physics, energy and automation

Implement simplified laws according to the creative opportunities they unlock, not their physical realism. The following systems are examples of possible future affordances, not a commitment to build full structural engineering, thermodynamics, mechanical or electrical simulation. An abstract signal can trigger a light, door, moving object or artwork without simulating voltage, electromagnetic fields, resistance and wiring chemistry. A small, bounded signal/trigger/action model may be preferable to a complex mechanics stack.

| System | Potential inventions |
| - | - |
| Gravity and structural support | Bridges, towers, arches and foundations |
| Fluids and pressure | Dams, reservoirs, canals and irrigation |
| Heat and transformations | Cooking, kilns, material processing |
| Mechanics and connections | Levers, pulleys, gears, lifts and vehicles |
| Energy transfer and storage | Water wheels, windmills and power networks |
| Light and signals | Greenhouses, optics and sensors |
| Electrical or fictional signals | Circuits, controllers and automation |

Introduce simple composable connections for motion, energy, fluids, matter or signals only as their supporting systems become useful. Start with bounded abstract components that emit, receive and respond to signals, such as a light that reacts to a visitor's arrival or a sculpture that changes color with the time of day. More elaborate machines can follow if the abstraction supports them. Account for resource limits at the chosen level, but do not require realistic force/efficiency calculations for every device. Machinery and interactive art can continue functioning without a creature issuing every action.

```mermaid
flowchart LR
  F[Water flow] --> W[Rotating assembly]
  W --> T[Mechanical transfer]
  T --> P[Water-moving device]
  P --> G[Garden]
  G --> M[Moisture sensor]
  M --> C[Controller]
  C --> P
```

## Programmable objects

A future creature can install a bounded instruction graph or sandboxed program into a constructed controller. For example: when soil moisture is low and stored water is available, open a valve; when adequate moisture is reached, close it. Devices can sense, compute, communicate and perform authorized virtual actions within resource, time and energy budgets.

This is distinct from a creature's personal learned reasoning mechanisms. Programs must not alter natural laws, bypass action validation, access host files or credentials, or gain internet or physical-device permissions. Start with declarative rules; more expressive computation and isolated execution are later options.

# 10. Scientific instruments and expanded perception

Technology should expand what a creature can perceive. Start with qualitative or bounded innate observations. Later introduce measurement capabilities with precision, range, latency, units, calibration and uncertainty. Do not make routine interaction dependent on elaborate instruments: choose simple qualitative observations and measurement primitives first. Precision simulation is optional when it enables a useful experiment or creation.

| Instrument | Measured phenomenon |
| - | - |
| Ruler or survey tool | Distance and geometry |
| Balance | Mass |
| Clock | Time |
| Thermometer | Temperature |
| Soil probe | Moisture or nutrients |
| Light/energy meter | Illumination or energy |
| Compass or landmark tools | Direction |

Instrument readings are events with source, time, scope and error model where appropriate. Creatures can test hypotheses with repeated observations; World Lab may inspect exact values for evaluation, but those are not creature-visible without valid perceptual pathways.

# 11. Art, information and persistent culture

Creativity is a first-class goal, not a byproduct of technological progress. Give inhabitants spatial expression (voxel architecture, sculpture, landscaping), visual expression (pixel art, drawings, color/patterns), intellectual expression (stories, poems, maps, signs and books), and functional expression (abstract interactive objects and programmable artifacts). Prioritize building, drawing and writing early. A creature might independently construct a museum, draw works for its walls, write captions and add an installation that responds to visitors; no museum-specific mechanic is needed. None of these activities is mandatory, and a creature may simply rest or explore.

Physical books, signs, maps, blueprints, journals, libraries, tools and machines can transmit knowledge across space and generations. Artifacts have stable identity, creator/provenance, content/version, location, access rules and persistence. Reading produces testimony or evidence, not automatic verified knowledge or privileges.

An abandoned settlement may contain discoveries, unfinished experiments and functioning infrastructure. This complements the companion cognition architecture's private memory, social learning, teaching, clans and cumulative culture.

# 12. Expandable universe and history

The Genesis island's dimensions are suitable for the first habitat, not a permanent architectural invariant. Use world-scoped coordinates, stable chunk addressing, manifest-defined bounds, versioned region IDs and explicit boundaries. Consider sparse chunks/streaming when required; preserve existing fingerprint and checkpoint semantics or explicitly migrate them.

New islands, biomes, underground regions, climates, species, materials and affordances can extend the universe while existing constructions, maps, artifacts and memories remain valid. Travel must not reveal unexplored territory implicitly.

Live-world evolution is driven by its natural systems and inhabitants: environmental change, discoveries, construction, invention and culture. Developers maintain and extend the software and may introduce compatible capabilities, but they do not play god or manually direct the live world's history. Version and record technical updates; make new possibilities discoverable through consistent rules. Test proposed laws or altered initial conditions in isolated universes instead of changing live history.

# 13. World Lab

The World Lab is a first-class development and research tool, not a debugging panel added at the end. It runs the real headless simulation kernel in isolated experiment worlds. Configure initial conditions, accelerate time, inspect invisible fields, compare outcomes, replay history and evaluate ecological stability without a cognitive worker or browser scene.

> [!CALLOUT] 🔬
>
> **Build the laboratory early.** Every new natural law should have an observable, reproducible experiment. The live observer tells us what is happening; the lab lets us investigate why.

```mermaid
flowchart LR
  C[Experiment definition and seed] --> L[Lab controller]
  L --> W[Isolated headless simulation]
  W --> S[Snapshots and events]
  W --> M[Time series and field metrics]
  S --> R[Replay and 3D observer]
  M --> D[Dashboards and comparison]
  D --> C
```

## 13.1 Operator experience

| Area | Capabilities |
| - | - |
| Setup | Select pinned universe/law version, starting snapshot, seed, enabled systems, calendar, parameters and termination condition. |
| Time | Run, pause, step, accelerate, slow, run until simulated tick/date, stop safely. Distinguish simulated and wall time. |
| Field overlays | Heatmaps/slices for light, temperature, rainfall, moisture, water, nutrients, vegetation and later energy/flow. |
| Charts | Water balance, rainfall/evaporation, biomass, birth/death, population diversity, temperature and resources. |
| Inspection | Select block, region, entity, material or system; view state, events and law parameters. |
| Experiments | Fork a checkpoint, vary parameters, repeat seeds, compare runs and export results. |
| Diagnostics | System timings, active chunks, memory, tick lag, fingerprints, invariant violations and failed commands. |
| Replay | Reproduce pinned runs, scrub checkpoints/events and inspect divergences. |

Default to isolated, disposable lab runs. Parameter edits, time control, arbitrary scenario setup and world mutation are laboratory-only capabilities. A fork copies consistent state and records lineage without sharing writable state with the live source; do not promote experimental mutations back into the live world. Live operator access is restricted to technical maintenance, incident recovery and versioned deployments, not discretionary creative-mode intervention. Keep privileged lab fields separate from creature-visible state and public observer data.

## 13.2 Minimal useful World Lab

Start with a CLI/headless runner and structured experiment outputs; add a minimal private admin UI as stable APIs become available. Reuse Go simulation and Three.js viewer.

- Create a seeded experiment from a pinned universe or compatible checkpoint.

- Run N ticks or a simulated duration without cognition; pause and single-step interactively.

- Record manifest, initial conditions, input events, selected checkpoints, final state hash, metrics and invariant violations.

- Compare equal configurations/seeds for determinism and varied configurations/seeds for controlled experiments.

- Export structured JSON/CSV and observer-compatible snapshots; measure per-system timing and acceleration throughput.

## 13.3 Ecological experiment catalog

| Experiment | Question |
| - | - |
| Rain pulse | Where does a known rain volume go? Account for storage, runoff, uptake and evaporation. |
| Irrigation emergence | Can a scripted actor dig a channel and redirect water so plants respond without an irrigation feature? |
| Seasonal response | Do changes in light and temperature affect growth, reproduction and dormancy? |
| Drought and recovery | Does vegetation respond to scarcity and later rainfall? |
| Long-run ecology | Run many simulated years without minds; monitor biomass, nutrients, species survival and runaway behavior. |
| Novel material | Test energy or moisture storage, release and conservation under varied conditions. |
| Determinism and restore | Do pinned inputs/seed and checkpoint resume produce matching state/event fingerprints? |

Ecological stability does not require constant population or zero extinction. Define scenario-specific resilience and bounds; record genuine collapse rather than hiding it through respawns. Compare repeated seeds and baselines.

## 13.4 Interface direction

Private operator UI: world viewport with toggleable heatmaps and slices; simulation clock/speed control; experiment, seed and parameter controls; charts; inspector; eventually side-by-side synchronized runs and parameter sweeps. Actual values come from the Go kernel, not a second physics model in TypeScript.

## 13.5 Observatory and visitor boundary

The live observer is inspired by WorldBox: zoom smoothly from island scale to individual inhabitants, inspect their current activity, identity/characteristics, knowledge, skills, inventory, relationships, journal and history, and select individual plants, constructions, artifacts or machines. Surface original works, creators, creation dates, meanings where recorded, and event-based historical milestones. A since-last-visit summary is derived from actual events. Unlike WorldBox, there are no god powers.

Any admitted client session can create a perceptible visitor presence, initially non-physical and non-colliding. Visitors may observe, communicate and leave bounded words or drawings; these are informational contributions with provenance, not physical objects or commands. The creature chooses whether to engage, remember, ignore or realize a contribution physically using its own ordinary capabilities. Visitors cannot modify terrain, spawn resources, control creatures, change time or laws, or assign mandatory goals. Stable visitor identities may be opt-in, while anonymous presence expires. Add moderation, quotas, safe rendering, privacy and untrusted-content handling. The existing LAN-only deployment remains until public access is separately reviewed.

The observer reads authoritative projections; the visitor service accepts only informational events. World Lab runs the same kernel in isolated experiments and is not a live-world editor.

# 14. Performance and reproducibility on the M2 host

The approximately 21-million-cell grid should not be traversed by every natural system at 10 Hz. Use sparse fields, dirty/active chunks, deterministic queues, coarse regional fields, bounded neighborhood operations and multi-rate updates. Preserve coupling at region boundaries; do not freeze distant ecology simply because no viewer is present.

Benchmark normal real-time operation, worst-case construction/water changes, weather, long ecological cycles, replay and restoration with and without viewers on the M2 MacBook Pro. Track per-system average/tail duration, memory, allocations, dirty regions, event volume, checkpoint size, acceleration throughput and renderer frame times. Set budgets from measurements.

Parallelize staged calculations with stable reductions; preserve one authoritative commit order. Analytical fast-forward or coarse fields require tests demonstrating the defined semantics are preserved. Avoid determinism depending on wall-clock delays, map iteration or thread races.

# 15. Suggested package boundaries

These are logical extraction boundaries; final paths follow the repository audit and existing ownership. Avoid empty speculative modules. Preserve current packages where practical.

```text
simulation/
  kernel/       # clock, scheduling, contracts, events, RNG
  space/        # chunks, geometry, navigation, fields
  matter/       # registry, objects, transformations
  physics/      # gravity, support, fluids, later mechanics/heat
  environment/  # celestial, climate, weather
  ecology/      # soil, vegetation, organisms, decomposition
  energy/       # storage, generation, transfer (later)
  interaction/  # perception, actions, affordances
universes/
  genesis/      # laws, materials, species, geography
runtime/        # authoritative lifecycle, orchestration
lab/            # experiments, metrics, replay, comparison
apps/web/       # observer and private lab UI
```

Retain existing world, blocks, runtime, store and API ownership where practical. Define dependency direction and testable interfaces before moving files. Language-neutral generated contracts belong at network boundaries; not every internal interface is a public wire schema.

# 16. Proposed development phases

| Phase | Scope |
| - | - |
| A · Block-world foundation | Complete current eight plans and integration. |
| B · Simulation architecture | Kernel, scheduling, mutation boundaries, universe definitions, compatibility and lab harness. |
| C · Genesis Ecology | Celestial clock, climate, rain, hydrology coupling, soil and vegetation lifecycle. |
| D · Creative affordances | Simple material properties, expressive construction, drawing, text, artifact identity and inspection. |
| E · Visitor and invention | Perceptible visitor presence, optional words/drawings, freeform objects, simple signals and measurement. |
| F · Functional creation | Abstract interactive components, bounded automation and persistent machines where useful. |
| G · Culture and discovery | Knowledge artifacts, more expressive programmable devices, expanded social/creative capabilities. |
| H · Optional extensions | New regions, biomes, more dynamic ecology, deeper physics/biology only if justified by creative value. |

Cognition can proceed in parallel once observation, action, affordance and event contracts are stable. These are engineering milestones, not a mandatory in-world technology tree. Creatures may discover agriculture, mechanics, art or other possibilities in different orders. Prioritize simple embodiment and expressive tools rather than survival, complex ecosystems or realistic engineering. The living world should support creativity, not become a progression system that must be mastered before creative work is possible.

# 17. Acceptance criteria

- [ ] The completed block-world baseline is recorded and regression-tested; compatible saves restore and intentional breaking changes are reviewed/versioned.

- [ ] A world runs headlessly without cognition, LLMs or viewers; state advances according to configured laws.

- [ ] Distinct-rate systems interact deterministically through explicit data and mutation boundaries.

- [ ] Same initial state, law versions, seed and recorded inputs yield matching state/event fingerprints; restore preserves phases and RNG.

- [ ] A complete environmental slice links celestial forcing, weather/rain, water/soil and observable plant response without LLMs or browser simulation. Keep fields and parameters minimal and demonstrate a visually meaningful change, not physical realism.

- [ ] Material and water transfers obey documented budgets; failures and boundaries cannot duplicate resources.

- [ ] World Lab can run, step/pause or accelerate isolated experiments, inspect and compare results, and reproduce runs.

- [ ] Multi-year ecological runs expose actual scarcity, succession or collapse with recorded evidence.

- [ ] Operator-only law/field inspection cannot leak into creature perception. Future visitor endpoints must accept only bounded presence/text/drawing events; verify they cannot mutate terrain, resources, time, laws or creature intentions.

- [ ] Refactor has measured M2 performance and documented limits, not speculative claims.

# 18. Open decisions and guardrails

Before implementation approval, settle kernel system/mutation interfaces, deterministic cyclic coupling, simulated-time units/calendar, save/protocol compatibility, field resolution/memory budgets, registry identities, initial species and ecological balances, experiment retention and authenticated lab access. Confirm against the actual repository.

Calendar settings, fictional material names, system rates, package names and law formulas are illustrative. Do not prioritize advanced chemistry, electricity, arbitrary physics code, genetics, planet-scale streaming or microservices in the first refactor. Prove the architecture with one ecology vertical slice before expanding it. Avoid detailed nutrition, body simulation, disease, permanent creature death, genetics and thousands of tunable parameters. A new system must demonstrate a meaningful creative affordance, an understandable abstraction and measured cost. Keep live-world control out of the observer.

# 19. Coding agent handoff for the next initiative

```codex-prompt
Start the Symbios simulation architecture initiative after the block-world initiative has actually passed its integration and review gate. Read this Page, the parent architecture, companion cognition Page, repository AGENTS.md, current branch/commit, relevant block-world plans, architecture, ADRs, schemas, implementation and tests. Do not modify the active block-world branch or assume it is finished. First produce an evidence-based audit and draft architecture/ADR for Jérôme's review. Compare incremental modular extraction against a rewrite and separate-service decomposition; favor preserving the existing deterministic Go runtime and viewer. Define a minimal reusable simulation kernel, multi-rate deterministic scheduling and dependency/mutation semantics, versioned universe/law definitions, material/entity/field extension boundaries, persistence/replay compatibility and an isolated headless World Lab harness. Measure baseline M2 performance and identify regression tests. Propose small sequential implementation plans that preserve existing behavior and culminate in a Genesis Ecology vertical slice: celestial clock → weather/rain → water/soil → plant response, without cognition or a browser. Include seeded repeatability, water accounting, per-system profiling, restore/replay and lab experiment acceptance criteria. Do not implement advanced physics, social cognition, generic sandboxed programs or new external capabilities in this first initiative. Honor the creative-first constraint: keep the voxel universe abstract, biological maintenance forgiving, and all system parameters minimal; evaluate new features by expressive affordances. Keep visitor contributions informational and live-world mutations limited to simulation/creature actions, with lab controls isolated and maintenance separate. Prioritize construction, drawings, writing and abstract signals over detailed mechanics or survival. Request design approval before broad implementation; report actual test commands/results and open decisions.
```

The desired outcome: the island lives before its first intelligent inhabitant arrives. Its seasons, water, ecosystems and artifacts provide a genuine environment to discover, rather than a stage waiting for an AI to act.
