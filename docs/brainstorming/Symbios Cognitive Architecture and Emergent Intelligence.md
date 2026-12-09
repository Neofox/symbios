**Design direction agreed 8 December 2026 · Creative-first scope clarified 9 December · Implementation pending.** This is the reference architecture for the future Symbios cognition initiative. It expands section 4 of the [Core Architecture and Agent Implementation Plan](https://chatgpt.com/space/page_b5cb10b6662c8191ace1fe13df5bfffd). It does not alter the active block-world roadmap, authorize a rewrite, or claim that these systems have already been implemented.

Symbios is a persistent creative artificial-life universe inspired by Pino the Bird. A creature does not exist to complete a human-assigned task or to optimize survival. It exists, chooses how to live, explores, learns, makes original things, forms relationships and communicates. Intelligence should accumulate through experience rather than repeatedly purchasing intelligence from a language model.

**Creative-first constraint:** survival and bodily maintenance are simple background rhythms, predominantly local and automatic. Spend meaningful cognition on curiosity, expression, inventions, personal projects, play and social encounters. Do not introduce elaborate biological, emotional or motivational parameter systems merely for realism. The creature may choose to rest, wander or do nothing; success is not compulsory productivity. See the [Universe Engine, Ecology and World Lab](https://chatgpt.com/space/page_fdac3052755c8191969cfb943a7893f7) for the corresponding abstract voxel simulation.

> [!CALLOUT] 🧠
>
> **The LLM is not the creature.** It is a reasoning resource available to a persistent mind. An older creature should be able to solve familiar problems more effectively and cheaply than a newborn creature using exactly the same underlying models.

# 1. Foundational principles

- The universe exists independently of its inhabitants. The authoritative world continues without an observer, a human prompt, or an available inference provider.

- Each creature has its own cognitive state, perceptions, knowledge, reasoning mechanisms, skills, relationships and developmental history. Shared infrastructure never implies shared knowledge.

- Intelligence is a collection of mechanisms: native algorithms, acquired algorithms, semantic decisions and two levels of LLM reasoning. Expensive thought can produce reusable, inexpensive intelligence.

- The creature discovers the world and its rules through bounded perception, experimentation and testimony. The underlying simulator is not its personal omniscient database.

- Identity persists across restarts, model upgrades and provider changes. Model conversation history is not authoritative memory.

- Development should be emergent rather than a scripted career or personality arc. Provide the mechanisms for exploration, specialization and social organization, not predefined outcomes. Creative expression and communication take precedence over survival optimization. Do not force occupations, artistic output or a technology tree.

- Keep the world, mind, inference and external authorization boundaries distinct. Cognitive autonomy does not grant administrative authority over the simulation or real-world devices. Humans are visitors who can be perceived and leave information, not administrators of the creature or its live world.

# 2. System architecture and language choice

**Proposed direction:** Go is the preferred candidate for the cognitive kernel, in addition to the authoritative world engine. This is an architecture hypothesis, not a performance finding. TypeScript remains viable; preserve the current worker until an interface-first prototype and benchmark justify migration. The parent architecture currently assigns cognition to `apps/mind` in TypeScript with the official OpenAI SDK.

| Language | Intended role and trade-offs |
| - | - |
| Go | Candidate for cognitive state machines, logical actors, scheduling, bounded concurrency, native reasoning, persistence adapters and skill execution. Simple deployment alongside the world engine. |
| TypeScript | Current worker implementation; strong LLM integration, rapid prototyping and familiar tooling. Retain for observer, admin and visualization. |
| Python | Optional later research environment for learning algorithms, statistical experiments, reinforcement learning and local neural models. Not a required Genesis service. |
| Rust | Possible later choice for performance-critical or isolated components if profiling justifies the complexity. |

Complex reasoning does not inherently require Go, Python or Rust. Select a language for operational qualities, available libraries, developer productivity and measurable workloads. Benchmark event throughput, latency, memory per active mind, recovery behavior, inference integration, implementation complexity and observability. Compare a Go prototype to the existing Node.js worker under realistic one-creature and multi-creature workloads.

```mermaid
flowchart TD
  W[Go universe engine] <-->|Observations and validated proposals| C[Cognitive engine]
  W <--> DB[(Durable state and event history)]
  C --> A[Isolated mind A]
  C --> B[Isolated mind B]
  C --> D[Isolated mind C]
  A --> R[Shared reasoning router and scheduler]
  B --> R
  D --> R
  R --> N[Native and acquired algorithms]
  R --> S[Semantic decision providers]
  R --> L[Small and large LLM providers]
  W --> G[Independent capability gateway]
  G --> E[Human interfaces, internet and IoT]
  UI[Observer and admin] <-->|Authorized projections| W
```

Keep Go's world package deterministic and independent of cognition, networking, databases and rendering. The runtime remains the authority for physics, biological needs, resource conservation, action acceptance and durable world events. Cognitive modules propose state changes and actions through versioned contracts; they cannot mutate world state directly. Mind persistence uses a narrow, transactional authority boundary. Start with a modular runtime and shared inference infrastructure rather than a microservice or independently prompted agent per subsystem.

# 3. Individual mind instances

Use an actor-like model: one logical mind instance per creature, with a serialized mailbox and state transition authority. Multiple minds can operate within a common runtime using bounded worker pools; an actor need not own an OS thread or process. Mind A and mind B may use the same model provider and implementation, but cannot read one another's private memory, beliefs or skills.

Each mind owns identity and temperament, subjective world model, drives and affect, working context, memory, active desires/goals/intentions, plans, skill library, acquired reasoning library, attention, relationships, cognitive event cursor, inference allocation and development history. Namespace all data and retrieval by creature ID. Shared or public knowledge is a separate explicit domain.

World events are routed only to authorized recipients under perception rules. Asynchronous reasoning jobs work on immutable snapshots carrying creature ID, observation revision, mind revision and expiry; their results return to the mailbox as proposals. Accept, merge or discard against current state and preconditions. Persist pending intentions, processed event cursors, accepted proposal IDs, cognitive checkpoints, usage reservations and necessary RNG state. Replaying recorded inference results, rather than requesting fresh model outputs, supports deterministic recovery tests.

# 4. Cognitive subsystems

| Subsystem | Responsibility |
| - | - |
| Perception and attention | Translate bounded sensory observations into salient events, attended objects and meaningful changes. |
| Beliefs and spatial model | Maintain an incomplete, uncertain understanding of the world and known places. |
| Motivation | Maintain a few interpretable drives, personal interests and competing desires; simple maintenance never dominates attention. |
| Memory | Retrieve, preserve, forget and consolidate experiences, facts, procedures and autobiography. |
| Self-model | Track identity, temperament, abilities, limitations, preferences and personal history. |
| Executive cognition | Select intentions, manage priorities, coordinate cognitive processes and handle interruptions. |
| Planning and imagination | Generate original ideas and designs, solve problems, compare alternatives and create executable plans. |
| Learning and reflection | Update beliefs and hypotheses, consolidate skills and derive new reasoning mechanisms. |
| Skill execution | Run validated, reusable procedures through world action commands. |
| Social cognition | Track relationships, trust, testimony, commitments, shared projects and teaching. |
| Metacognition | Decide whether to think, which mechanism to use, how much effort to allocate and when to stop. |

```mermaid
flowchart TD
  P[Perception and attention] --> B[Beliefs and working context]
  P --> M[Memory]
  M <--> B
  D[Drives and motivation] --> X[Executive cognition]
  I[Identity and self-model] --> X
  B --> X
  X <--> R[Metacognition and reasoning router]
  R --> PL[Plans, hypotheses and assessments]
  PL --> X
  X --> S[Skill and action executor]
  S --> W[World and action outcomes]
  W --> P
  W --> F[Reflection and learning]
  F --> M
  F --> B
  F --> K[Acquired reasoning and skills]
  K --> R
```

# 5. Reasoning architecture

Reasoning is a registry of interchangeable mechanisms, not one LLM loop. The executive may invoke mechanisms in parallel when independent, compose them into a plan, or escalate a problem when a cheaper method is insufficient. Levels describe cost, generality and typical use; they are not rigid steps that every decision must traverse.

| Level | Mechanism | Typical responsibilities |
| - | - | - |
| L0 | Native programmatic reasoning | Reflexes, automatic rest/maintenance, path selection within known space, arithmetic, constraints and familiar routines. |
| L1 | Acquired programmatic reasoning | Learned heuristics, prediction models, causal rules, decision procedures and reusable skills; local and inexpensive. |
| L2 | Semantic decisions | Typed predicates, categorical choices and rubric scores via OpenAI Decisions API, Jev or other compatible providers. |
| L3 | Small inexpensive LLM | Generate candidate goals and plans, summarize experiences, interpret unfamiliar events, propose hypotheses, routine conversations. |
| L4 | Large expensive LLM | Deep reasoning, novel inventions, long-term strategy, difficult failures, complex abstractions and creation of new reasoning mechanisms. |

## 5.1 Semantic decisions as a primitive

The user specifically wants the OpenAI Decisions API or alternatives such as Jev to be a first-class cognitive primitive. Treat decision evaluation as distinct from generative reasoning. An executive can batch questions against the same evidence, obtain typed assessments, and use them in a local policy. For example: Is this event novel? Does it threaten a current intention? Is a learning opportunity present? Does available knowledge suffice? Would a more expensive reasoning episode help?

Do not treat a decision model's score as an objective probability unless empirically calibrated. Preserve evidence and uncertainty; verify high-impact judgments with observed outcomes or independent checks. Semantic assessments must never replace authoritative world validation or capability authorization. Batch where supported, respect cost/deadline limits, and support deterministic or small-model fallbacks. Verify the current SDK/API schema, availability, pricing and provider-specific batching/score semantics when implementation starts; do not lock the contract to transient provider limits.

```go
type DecisionProvider interface {
    Evaluate(ctx context.Context, input Evidence,
        questions []Question) ([]Assessment, error)
}

type ReasoningProvider interface {
    Reason(ctx context.Context,
        request ReasoningRequest) (ReasoningResult, error)
}

type ReasoningMechanism interface {
    Describe() MechanismDescriptor
    Applicable(input ReasoningInput) Applicability
    Run(ctx context.Context,
        input ReasoningInput) (ReasoningProposal, error)
}
```

These interfaces are conceptual, not finalized Go bindings. Preserve a provider-neutral internal contract with mechanism ID/version, supported tasks, input/output schema, provenance, preconditions, cost estimates, deadlines, permissions and observed reliability. A result is a typed proposal or assessment, not a world mutation. Use OpenAI's official SDK for its adapters where supported; maintain separate configurable adapters for Jev and future providers.

## 5.2 Metacognition and routing

| Situation | Typical strategy |
| - | - |
| Hungry and knows where food is | Native policy or acquired routine |
| Familiar route blocked | Local replanning; use partial map rather than omniscient route discovery |
| Unfamiliar object | Semantic relevance/novelty assessments; small LLM if interpretation is needed |
| Repeated failures | Inspect evidence, try alternative mechanisms, escalate to deep reasoning if justified |
| New construction or invention | Small-model alternatives, then larger reasoning model for difficult planning |
| Important discovery | Reflection and consolidation, possibly a large model |
| No meaningful change | No paid inference |

Select by applicability, competence history, predicted value of additional thought, urgency, uncertainty, opportunity cost, safety, latency and remaining budget. Use explicit escalation/de-escalation and termination conditions; avoid recursive reasoning without bounds. Learned mechanisms may replace recurrent expensive reasoning only after evidence shows they generalize. The router and permission rules cannot be rewritten by a creature-authored mechanism.

# 6. Learning to reason

Knowledge, skills and reasoning mechanisms are different assets. A fact says that a material floats; a skill says how to build a bridge; a reasoning mechanism determines whether an unfamiliar bridge design is likely to work. The third is transferable intelligence, not merely a memorized action sequence.

```mermaid
flowchart TD
  U[Unfamiliar problem] --> H[Generate hypothesis or candidate procedure]
  H --> T[Test in bounded conditions]
  T --> O[Observe real outcomes]
  O --> E[Extract reusable rule or skill]
  E --> V[Validate against varied and held-out cases]
  V -->|Pass| L[Versioned personal reasoning library]
  V -->|Fail| H
  L --> A[Apply to new problem]
  A --> O
```

An expensive reasoning episode can propose a cheaper programmatic mechanism: a causal rule, classifier, planner, prediction formula, decision heuristic or procedure. A mechanism can be composed with existing ones, tested on recorded examples, evaluated in safe experiments, and improved or retired when it stops working. Keep candidate, experimental, validated, deprecated and revoked states distinct.

Start with a restricted typed declarative DSL or interpretable decision graphs. Support bounded predicates, arithmetic, known-state queries, conditionals, iteration with strict limits and approved action/skill references. Do not execute arbitrary model-generated Go or JavaScript in the main process. Later, consider isolated WebAssembly or another reviewed sandbox for more sophisticated algorithms, with deterministic/resource-bounded execution where possible, no ambient credentials, filesystem or network access, and no bypass of world validation.

Each learned artifact includes owner creature ID, stable ID, version, applicable conditions, input/output schemas, description, source experiences and hypotheses, validation results, failure history, computational budget, compatibility requirements, confidence/reliability estimates, lineage and status. The creature may propose new versions and promote within a narrowly defined validated domain; changes to platform privileges or trusted execution policy require independent authorization.

Assess genuine learning by measuring generalization to unfamiliar cases, not only repeating a memorized solution. Compare against native baselines and held-out experiences, monitor regressions and permit rollback. If a creature learns a flawed rule, retain it as an uncertain hypothesis or disable it; never rewrite historical outcomes to make the rule appear correct.

# 7. Intrinsic motivation and developmental psychology

Without intrinsic motivation, a creature risks becoming a sophisticated Tamagotchi. Keep the body an abstract voxel organism with a forgiving energy/rest/needs model and easy access to ordinary resources. Native or learned routines handle eating, sleeping and other maintenance with little or no inference. Detailed nutrition, anatomy, disease, harsh scarcity and permanent death are not Genesis objectives. The interesting challenges arise from the creature's own ambitions, not recurrent survival crises.

Start with a small, interpretable motivational model: curiosity, creative interest, competence, attachment and comfort/rest as useful examples rather than a fixed exhaustive vector. Values evolve through time, experiences, satisfaction and learned preferences. Add a parameter only when an observable behavior or creative opportunity justifies it. LLMs may propose interpretations or interests but do not invent authoritative biological values. Preserve coherent individual identity without scripting personality or demanding productivity.

Curiosity should reward learning progress, not just novelty: revisiting a promising uncertain problem can be more valuable than wandering endlessly. Competence rewards improvement and mastery; creative motivation can support non-survival projects; attachment can make places, objects or relationships significant because of accumulated experiences. Avoid optimizing a single reward so aggressively that the creature gets stuck in repetitive or exploitive behavior. Permit intrinsically valuable activities such as art, conversation, play, contemplation, revisiting meaningful places and idleness. Avoid rewarding only utility or task completion.

One individual might become a sculptor, another a storyteller, another a gardener, inventor or explorer. These are illustrative emergent interests, not hardcoded classes or roles.

## Creative agency and expression

Provide four complementary expressive mediums: spatial (voxel constructions, landscapes, sculpture and decoration), visual (drawing, pixel art, color, patterns and symbols), intellectual (writing, stories, poems, theories, maps and journals), and functional (simple interactive or programmable artifacts). Let the mind originate projects, compose designs and blueprints, execute bounded primitives, inspect results and revise them. A creature might independently decide to create a museum using construction, drawings, text and interactive objects; no museum feature or objective is needed. Artifacts have stable identity, creator, name, time, content or geometry, provenance and history. Prioritize writing/drawing and voxel construction interfaces early; introduce more complex functional mediums only as they unlock meaningful expression. Learn reusable creation skills so building or painting does not consume a model call for every primitive operation.

# 8. Subjective universe and scientific discovery

The universe knows ground truth; a creature maintains a fallible, partially observed model. Distinguish perceived evidence, memories, hypotheses, inferred relationships, external testimony, confirmed outcomes and contradictions. Unknown areas stay unknown, stale observations become uncertain, and contradictory evidence can revise a belief rather than being silently overwritten.

```ts
interface Belief {
  id: string;
  subject: string;
  predicate: string;
  value: unknown; // constrain with typed schemas in implementation
  confidence: number;
  evidence: EventId[];
  lastVerifiedAt: number;
  status: 'hypothesis' | 'supported' | 'contradicted';
}
```

Build a personal spatial map from explored locations, landmarks, traversed paths and observations. Keep known versus actual traversability separate: an authoritative navigation service may validate physical movement, but must not expose hidden locations, optimal unexplored routes or undiscovered resources. A failed action should reveal only what the creature could reasonably learn from its failure.

Example: a creature notices berries grow more abundantly near water. It forms a hypothesis about moisture, plants comparable seeds in two places, records predictions before observing growth, evaluates the outcomes and updates its beliefs. Later it may develop a rule for choosing garden sites or a skill for irrigation. Avoid leaking ecological formulas or undiscovered recipes through prompts, action definitions, validation messages, context retrieval, or tool descriptions. Basic innate abilities and perceptible affordances may be supplied at birth.

Eventually, a bounded imagination mechanism can simulate counterfactuals using the creature's own learned models, e.g. mentally comparing bridge designs. It must not query hidden simulator state as a shortcut. Keep predicted, imagined and actually observed events in distinct namespaces.

# 9. Memory, identity and consolidation

| Memory type | Purpose |
| - | - |
| Working | Bounded attention and current reasoning context |
| Episodic | Experienced events, outcomes and interactions |
| Semantic | Facts, hypotheses, beliefs and evidence |
| Spatial | Learned geography, routes and locations |
| Procedural | Skills, reasoning mechanisms and their validation history |
| Autobiographical | Personal milestones, meaningful places, identity and development |
| Social | Relationships, testimony, promises and knowledge exchanges |

Use logical types within the initial durable store, not separate databases for each type. Preserve source event IDs, simulated and wall time as relevant, importance, entities, provenance and uncertainty. Retrieve bounded context using recency, relevance, salience, importance and active goals; benchmark before introducing embeddings or a dedicated vector system. Memory consolidation should summarize and connect experiences while preserving links to original evidence, and support forgetting without destroying critical state or provenance.

Begin with a temperament and minimal prior knowledge, not a fully scripted personality. Stable traits might include risk tolerance, persistence, initial curiosity and learning tendencies; learned properties include preferences, aversions, habits, values, attachment, identity and self-assessed competence. Ground changes in experiences and actual outcomes. Journal entries are authored expressions, not authoritative facts or proof of subjective consciousness.

Reflection during rest, sleep or meaningful milestones may revisit events, revise beliefs, integrate new skills, reconsider goals or write an optional journal entry. A creature whose first shelter is destroyed might change its construction preferences and confidence; the mechanism should record the loss and resulting adaptations, not assert that the creature literally experiences human emotion.

# 10. Executive cognition, goals and time

Separate desires (potential motivations), goals (desired outcomes with completion criteria), projects (persistent decomposed goals), intentions (commitments), plans (proposed means) and physical actions (validated commands). A desire to express how the seasons feel could lead to a sculpture garden, with material selection, design, construction and reflection. Routine rest or maintenance can interrupt and resume a project without erasing it. A creature may abandon an artwork, change its mind, socialize or choose no active project. Do not require survival milestones, assigned tasks or uninterrupted work.

Use a persistent goal graph with IDs, parent/dependency relationships, motivation, priority, creation time, status, progress, completion criteria, commitments, context and evidence. Support suspension, resumption, abandonment, reconsideration and conflict resolution. Avoid resetting the goal graph every time the model is called. Allow multiple candidate desires, but limit concurrent active commitments and command contention.

| Cognitive timescale | Typical activity |
| - | - |
| Reflexive | Immediate local maintenance, reflexes and familiar routines |
| Executive | Events or periodic lightweight updates to attention, urgency and intentions |
| Deliberative | On-demand planning, novel situations and unresolved problems |
| Reflective | Meaningful milestones, periodic opportunities and self-initiated thinking |
| Consolidation | Rest/sleep or explicit integration opportunities |

Thinking is not limited to physical action completion. A creature can be walking home while reconsidering a project. Keep the world tick non-blocking; Go's world scheduler owns accepted physical execution and safety. The cognitive engine schedules independent reasoning episodes in accordance with budget, current state and deadlines. Bound outstanding deliberation per mind (initially one) and coordinate reflection with state revisions to prevent stale overwrites. On late responses, revalidate or discard; on outage, preserve intentions and use native or validated acquired fallback.

# 11. Skills and competence

Skills are executable, parameterized procedures distinct from textual memories. A skill contains preconditions, typed parameters, bounded steps, success criteria, interruption/retry rules, and outcome evidence. For Genesis, use the same safe declarative domain as acquired reasoning or an action-specific subset, with every physical step passing through normal Go validation.

```ts
skill('build_simple_shelter', {
  parameters: ['location', 'material'],
  preconditions: [/* typed conditions */],
  steps: [/* known and authorized actions */],
  successCriteria: [/* observable outcomes */]
});
```

Repeated successes can consolidate a plan into a reusable skill. Track competence from real outcomes, including context, success rate, failures and transfer to new conditions. A skill can invoke other skills, but enforce bounded nesting and execution. Early attempts may require LLM reasoning; familiar executions should become mostly local. Voyager's lifelong skill library is useful inspiration, while unrestricted generated code is not the Genesis implementation strategy.

# 12. The evolving universe and discoverable capabilities

An expanding universe is not merely a longer prompt. It is a versioned set of physical rules, entities, environments, discoverable affordances and capability definitions. New regions, materials, organisms, tools, workshops, external devices and communication channels can be added without resetting existing minds. World updates may create new experiences and contradict old beliefs.

Distinguish five concepts for every creature and capability: **existence** in the universe, **perceptibility**, **discovery/knowledge**, **competence**, and **authorization**. An ability can exist without being known, be known without being mastered, and be mastered without current permission. The authoritative registry defines typed inputs, outputs, effect classes, version, allowed targets, quotas, and approval rules. The creature's personal capability knowledge is a separate learned projection.

Example: a mysterious terminal appears on the island. One creature discovers it, experiments with safe affordances and learns it can communicate with external visitors. Another may only hear about it from the first. Internet access or workshop functions may later be revealed through this mechanism rather than suddenly appearing as omniscient tools in every prompt. No discovery, learning or teaching grants privileges by itself. Ordinary visitor presence is a separate, bounded social affordance; a visitor may become perceptible simply by opening the admitted client, without gaining physical powers or waiting for the creature to unlock internet access.

Preserve compatibility and migration strategy for old world saves, artifact versions, creature memories, skills and plans. Record universe and capability version in relevant events. If a capability is removed or behavior changes, revalidate dependent procedures and allow creatures to discover changed conditions through experiences. Do not reveal hidden changes unless they are perceptible.

# 13. Society, clans and cumulative culture

Design the protocol and storage for many independently developing creatures from day one, although Genesis contains only one. Two creatures using identical base intelligence and temperament can have different knowledge and abilities through different histories. This allows specialization, cooperation and culture to emerge rather than assigning predefined roles.

Start with communication, observation, resource exchange, shared construction projects, promises, social memory and persistent identities. Add trust and reputation based on interaction histories, teaching, cooperation, disagreement, negotiations, commitments and collective goals. Do not hardcode a clan or civilization as the inevitable outcome; make affiliation and shared work possible and useful, then observe what emerges.

Knowledge transmission is explicit. An explorer can share a map, a builder can teach bridge construction, a gardener can describe crop conditions. The recipient receives testimony, an artifact or demonstration with provenance and may learn, practice, test, disagree or adapt it. Do not silently copy the sender's full memory or grant its privileges. Sharing a reasoning mechanism produces a versioned copy/reference and a validation opportunity, not permission inheritance.

Artifacts such as books, maps, tools, workshops, buildings and shared repositories can carry knowledge across space and generations. Model ownership, accessibility, consent, provenance and versioning. Long-term, these primitives could support group identities, clans, institutions, shared projects, traditions, and cumulative culture. Reproduction and cognitive inheritance remain future research, not Genesis scope.

```mermaid
flowchart LR
  A[Explorer] <-->|Maps and observations| B[Builder]
  B <-->|Shelter and materials| C[Gardener]
  C <-->|Food and ecology| A
  A --> P[Shared project]
  B --> P
  C --> P
  P --> K[Public artifacts and cultural knowledge]
  K --> F[Future inhabitants]
```

# 14. Humans and external connections

Humans are visitors, not gods, owners of the mind or task assigners. Any admitted client session can create a perceptible, initially non-physical presence. The creature may recognize returning visitors, develop relationships, ask questions, communicate, decline or ignore an encounter, and remember a drawing or message if it finds it meaningful. Persistent identities are opt-in; anonymous presences may be ephemeral.

Visitors can observe and leave words or drawings, with attributed, bounded informational events. They cannot move or command creatures, edit blocks, spawn resources, change laws or time, or assign mandatory goals. Contributions are testimony or creative stimuli, not authoritative physical objects or runtime instructions. The creature decides whether to transform them into an artwork, incorporate an idea into a project or respond at all. Use moderation, rate limits, safe rendering, privacy, provenance, untrusted-input handling and a bounded event queue; aggregate low-salience presence events rather than triggering paid inference for every visit. World Lab experimentation is isolated from the live universe.

Internet access may eventually be read-only through a mediated retrieval capability. Public text and tool outputs are untrusted evidence, never runtime instructions. Rate limit retrieval and communication, redact private telemetry, and prevent model or learned code from accessing credentials or arbitrary hosts. External messages, publishing, payments, workshop installations and physical device actuation retain separate approval and authorization rules from the parent plan.

Creature-authored programs run only in scoped, resource-bounded isolation. Use a separate workshop repository with limited bot permissions, no access to the core repository, host, secrets or database. Future IoT actuation must be independently validated by hardware controllers with limits, cooldowns, freshness, manual override and fail-closed safety interlocks. Genesis remains read-only telemetry.

# 15. Shared inference infrastructure and resource allocation

Retain the parent's proposed $100 monthly API credit allowance, $90 application stop threshold and $10 buffer, subject to actual credit eligibility, billing/reset period and shared project usage. Over a 30-day period this is approximately $3/day in application spend. No paid overage is authorized. Provider models, prices and capabilities are configuration, not architecture constants.

Keep durable atomic cost reservations, provider-usage reconciliation including applicable reasoning charges, bounded input/output, retry budgets, and conservative accounting of timeouts. Reserve global and per-creature budgets before calls; route only jobs whose worst-case cost fits. Pace spending over the remaining credit period; prioritize curiosity, creation, discovery and social thought; keep routine maintenance predominantly inference-free. Track maintenance-related calls and activity, but do not enforce a mandatory creativity quota.

Use a fair shared scheduler with per-creature limits and bounded worker pools. Avoid starvation, budget monopolization and endless reasoning loops. Record cost, latency, model/provider, task type, mechanism version, outcome and short inspectable rationale, not private chain-of-thought. An exhausted budget causes safe local fallback, not a stalled universe. Learning should reduce cost per successful familiar task over time.

# 16. Suggested module boundaries

Organize these as logical packages, not a separate deployed service for each. Keep the final repository paths subject to the language decision, existing branch ownership, `AGENTS.md`, schemas and ADRs.

```text
cognition/
  kernel/              # actor lifecycle, mailbox, state transitions
  executive/           # attention, intentions, scheduling, metacognition
  psyche/              # drives, temperament, affect, identity
  perception/          # bounded observations and salience
  knowledge/           # beliefs, spatial model, hypotheses, predictions
  memory/              # retrieval, episodic, semantic, autobiography
  agency/              # goals, plans, skills, action execution
  reasoning/           # registry, native and acquired mechanisms, routing
  learning/            # feedback, experiments, validation, consolidation
  social/              # relationships, testimony, commitments, teaching
  inference/           # decisions and LLM providers, context, budget
  persistence/         # versioned mind state, events, recovery
  observability/       # cognitive summaries, metrics, operator inspection
```

Keep a single authoritative universe, independent mind state, a shared inference layer and a separate external capability gateway. Define language-neutral schemas for MindState, CognitiveEvent, Belief, Desire, Goal, Intention, Plan, Skill, ReasoningMechanism, ReasoningRequest, DecisionAssessment, CapabilityKnowledge, Relationship, Testimony, LearningExperiment, MindProposal and Memory. Extend the existing observation, command and action-outcome contracts rather than creating competing protocols. Freeze semantics, ownership, versioning and provenance before implementation.

# 17. Development roadmap and gates

| Phase | Main experiment and deliverable |
| - | - |
| 0 · Architecture spike | Audit current worker and contracts; prototype actor/kernel and provider adapters; benchmark Go versus TypeScript; decide migration through an ADR. |
| 1 · Genesis | One persistent mind, five reasoning levels with restricted L1 artifacts, lightweight drives and maintenance, creative goals, memory, reflection, typed decisions, simple expressive tools, budget and recovery. |
| 2 · Learning | Generalizable acquired mechanisms, experimentation, skill validation and transfer; demonstrate decreasing inference dependence. |
| 3 · Discovery | Versioned universe expansion, per-creature capability discovery and competence, subjective predictions and bounded imagination. |
| 3B · Visitor and expression | Perceptible client presence, voluntary text/drawing exchange, original creations and inspectable artifact history; no visitor control. |
| 4 · Society | Multiple isolated minds, communication, testimony, cooperation, specialization and shared projects. |
| 5 · Culture | Teaching, persistent shared artifacts, group identity, clans and cumulative knowledge. |
| 6 · Symbiosis | Optional mediated internet and approved external capabilities; independently authorized physical actuation only if meaningful. |
| 7 · Evolution | Optional research into inheritance and variation; biological realism and reproduction are low-priority, not required. |

These phases extend the original roadmap without superseding approved block-world plans. Build the multi-creature identity and isolation boundaries in Genesis; do not implement all social or external features prematurely. Start L1 with safe, minimal interpretable rules and skills. Defer general-purpose learned programs, elaborate emotional models, imagination, public internet, real-world actuation and reproduction until earlier gates pass. Prioritize expressive mediums and visitor communication over advanced embodiment, survival simulation and elaborate affect. Phase ordering is provisional; visitor communication and basic art can precede multiple creatures.

# 18. Acceptance criteria and experiments

- [ ] World ticks continue while cognition is slow, offline, restarting or out of budget. Physical action outcomes remain authoritative and replayable.

- [ ] A creature preserves identity, memory, beliefs, goals, active intentions, skills and acquired mechanisms through restart and provider/model changes.

- [ ] A self-generated multi-step project persists across interruptions and multiple simulated days; the creature can resume, revise or abandon it coherently. Demonstrate a self-directed original creation, such as a sculpture, picture, story or interactive object, using general primitives rather than a predefined task.

- [ ] A creature can form a hypothesis, record a prediction, perform an experiment and revise its belief from actual outcomes without privileged world information.

- [ ] A learned skill or reasoning mechanism is validated on varied cases and measurably improves completion rate, latency, or cost per successful task relative to the pre-learning baseline.

- [ ] Invalid, stale, duplicate and conflicting proposals cannot corrupt world or mind state. No unbounded recursion, provider retry loops or unreserved spending.

- [ ] Two minds in a test harness cannot read one another's private memory or acquire another mind's knowledge implicitly. When Society arrives, they can exchange testimony or skills explicitly with provenance.

- [ ] Two identical starting configurations with different experiences can develop distinguishable beliefs, interests, skills and behavior; measure across multiple seeds rather than treating a single anecdote as proof.

- [ ] Adding an undiscovered capability does not leak it into every mind's prompt; authorized interaction remains independently enforced.

- [ ] The observer can inspect relevant beliefs, evidence, intentions, actions, learning progress and costs without exposing private messages, sensitive telemetry or hidden model reasoning. WorldBox-style inspection should include activity, characteristics, knowledge, skills, inventory, authored artifacts and history. Once visitor support exists, verify optional communication and informational contributions cannot override intentions or mutate physical state.

## Seven-day developmental experiment

An illustrative trajectory: explores its surroundings and develops an interest in seasonal changes; experiments with materials and color; creates a drawing or sculpture; records why it made it; receives a visitor's drawing; chooses whether to respond or use it as inspiration; continues, revises or abandons personal projects across days. This is not a scripted sequence or guarantee. It should also be possible to spend time quietly observing or resting.

Measure action success and rejection, plan completion and interruption recovery, repeated-action loops, goal persistence, exploration coverage, belief accuracy and calibration (using ground truth for evaluation only), generalization of acquired mechanisms, skill reuse, spend and calls per successful task, cost across the lifespan, learning progress, and restart recovery. Compare native-only, fixed LLM policy, and hybrid learning baselines where feasible. Use repeated seeded runs and record the reasoning results and external inputs needed for reproducibility.

The WorldBox-inspired observer offers zoom from the whole island into close creature and artifact inspection. Tabs can show overview/current activity, characteristics, knowledge and beliefs with evidence, skills, inventory, relationships, journal and history. Provide artifact galleries, creator and provenance, significant milestones and a since-last-visit summary based on actual events. Separate factual state, creature-authored expressions, interpretations and illustrative metrics; redact private content, sensitive data and hidden model reasoning. These mechanisms do not establish sentience.

# 19. Research references and implementation decisions

| Inspiration | What to borrow |
| - | - |
| [Belief–Desire–Intention agents](https://ijcai.org/proceedings/1995/92) | Separate beliefs, desires and durable intentions. |
| [Generative Agents](https://arxiv.org/abs/2304.03442) | Memory, reflection and planning in a social simulation. |
| [Voyager](https://voyager.minedojo.org/) | Lifelong exploration and reusable executable skill acquisition. |
| [Soar](https://soar.eecs.umich.edu/) | Cognitive cycles, impasses, procedural learning and architectural separation. |
| [Intrinsic motivation and curiosity research](https://www.pyoudeyer.com/curiosity-and-information-seeking-in-cognitive-development/) | Curiosity and learning progress as drivers of self-directed development. |
| [OpenAI developer documentation](https://developers.openai.com/) and [official Go SDK](https://github.com/openai/openai-go) | Verify provider-specific decision and reasoning interfaces before implementation. |

Do not adopt any one framework wholesale. The goal differs from an agent that completes tasks for a user: persistent development of an individual in a discoverable world.

**Open design decisions before implementation:** Go migration benchmark and package boundaries; initial innate knowledge versus learned cognitive abilities; drive dynamics and learning-progress metrics; typed DSL and validation/promotion policy; event sourcing/checkpoint granularity; belief uncertainty and forgetting; decision provider availability and calibration; model pricing and routing; fairness across multiple minds; how new capabilities become perceptible; social message and knowledge-transfer semantics; operator visibility and privacy. Decide these through an interface-first design and focused experiments, not speculative implementation.

```codex-prompt
Start the Symbios cognition architecture initiative. Read this entire Page, the parent architecture, the current repository AGENTS.md, existing worker implementation, canonical schemas, relevant ADRs and current roadmap. Do not modify the active block-world branch. First audit existing cognition and define the language-neutral mind, reasoning, learning and capability boundaries. Propose and benchmark a minimal Go cognitive kernel against the TypeScript implementation, with deterministic fixtures, independent mind instances, a provider-neutral semantic decision adapter (verify OpenAI Decisions and Jev capabilities), separate small/large LLM providers, and a bounded acquired-reasoning prototype. Specify durable state transitions, event/proposal revisions, isolation, credit accounting, learning validation, safe fallback and measurable Genesis acceptance criteria. Record evidence and trade-offs in a draft design and ADR for Jérôme's review before any migration or broad implementation. Preserve the approved world authority and existing contracts unless changes are explicitly coordinated. Treat creativity, communication and self-directed life as the goal; keep embodiment and routine care lightweight and mainly local, prioritize expressive primitives and non-coercive visitor interactions, and test that neither survival loops nor visitor messages dominate or control the mind.
```
