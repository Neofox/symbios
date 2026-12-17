[![Symbios — A voxel world for artificial life](docs/wiki/public/symbios-social-preview.jpg)](https://neofox.github.io/symbios/)

<p align="center">
  <strong><a href="https://neofox.github.io/symbios/">Field guide</a></strong> ·
  <a href="https://neofox.github.io/symbios/models.html">3D gallery</a> ·
  <a href="https://neofox.github.io/symbios/lab.html">World Lab</a> ·
  <a href="https://neofox.github.io/symbios/roadmap.html">Roadmap</a> ·
  <a href="#quickstart">Run locally</a>
</p>

**Symbios** is a persistent voxel world that keeps running when you close the browser. On Genesis Island, rain fills ponds, roots compete for water, and [removing one block](https://neofox.github.io/symbios/lab.html#one-dig-two-outcomes) can bring water to a thirsty carrot.

The goal is to watch a creature decide how to live, what to build and what to learn. Today the creature follows scripts. Before the creature starts making its own decisions, we’re testing whether [forests can replace lost trees](https://neofox.github.io/symbios/roadmap.html#why-the-gate-is-still-open).

## How the island works

[![Rain feeds surface water, which soaks into soil. Roots take up water and nutrients, and decay returns nutrients to soil. The creature digs channels, sows and harvests crops, and turns materials into tools in the workshop, where daylight affects what it can make.](docs/world-systems.svg)](https://neofox.github.io/symbios/how-it-works.html)

## Building a workshop

<p align="center">
  <a href="https://neofox.github.io/symbios/recipes.html#follow-the-charcoal"><img width="49%" src="docs/wiki/public/media/workshop-day.jpg" alt="The creature builds a loom beside a firing kiln and a fermenting still."></a>
  <a href="https://neofox.github.io/symbios/recipes.html#working-after-dark"><img width="49%" src="docs/wiki/public/media/workshop-night.jpg" alt="A torch lights the same workshop and its finished loom after dark."></a>
</p>

These two moments are **over 13 island days apart**. In one [recorded trip](docs/superpowers/evidence/2026-12-15-w6/trip.md), the creature grew flax and wheat, built five workstations and completed all 14 crafting chains.

[Watch the kiln fire](https://neofox.github.io/symbios/recipes.html#follow-the-charcoal) · [Replay the full trip](docs/running.md#building-a-workshop)

## Quickstart

Run a nine-minute workshop demo with [mise](https://mise.jdx.dev/). You’ll see the creature gather materials, make a knife, build a workbench and craft a stool to rest on. No Docker or API key required.

**1. Install the tools and dependencies** from the repository root.

```sh
mise install
mise exec -- pnpm install --frozen-lockfile
mise exec -- go mod download
```

**2. Start the Three.js observer** in the first terminal.

```sh
mise exec -- pnpm --filter @symbios/web dev
```

**3. Start the Go simulation** in a second terminal, then open [Genesis Island](http://127.0.0.1:5173/).

```sh
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/workshop.json \
  mise exec -- go run ./cmd/runtime
```

Stopping the runtime clears this demo. To keep a world between visits, [set up a file store or PostgreSQL](docs/running.md#storage).

## Private World Lab

World Lab runs the same deterministic Go simulation in isolation. [Compare two gardens](https://neofox.github.io/symbios/lab.html#one-dig-two-outcomes) with the same weather and a single block changed, or [run the experiment locally](docs/running.md#private-world-lab) to inspect how much water reaches the roots. A small lab world also [runs four seasons](https://neofox.github.io/symbios/lab.html#a-year-of-seasons), with snow, frozen ponds and bare trees in winter.

## Working in this repo

- [Running Symbios](docs/running.md) covers scripts, saves, tests and the project layout.
- [Architecture](docs/architecture.md) · [Decisions](docs/adr/) · [Contracts](contracts/README.md) · [Contributor instructions](AGENTS.md)
- [World-first plan](docs/superpowers/plans/2026-12-10-world-first.md) · [Experiment reports](docs/reviews/) · [Recorded results](docs/superpowers/evidence/)
