# The creature's own computer: execution plan

**Date:** 24 December 2026 · **Design:**
[The creature's own computer](../specs/2026-12-23-creature-computer-design.md), approved by
Jérôme on 24 December · **Decision:** [ADR 0031](../../adr/0031-the-creatures-own-computer.md) ·
**Branch:** `creature-computer`, cut from `main` at `c3c2457`

**Goal.** The creature sits down at a small computer in its cottage and makes things of its
own there. Nothing it does there can matter to anybody else.

**How it runs.** One executor builds the steps in order, as with the creature foundations;
the viewer's part is built beside it. Each step ends with a test that tries to break out,
and nothing goes live before those attempts fail. Only Jérôme merges.

## Decisions, each open to a veto

| # | Decision | Why |
| - | - | - |
| E1 | The world gets a desk and no action for typing. | A replay must not depend on what a computer said. |
| E2 | One thought gives one thing to type, every 35 seconds at most, 240 a day of the island. | It stays readable for whoever watches, and an hour costs a few cents. |
| E3 | It sits there for 3 to 30 minutes at a time, and its thoughts about the island wait. | As with fishing: one thing at a time. |
| E4 | The machine's program runs behind a fence of macOS, because Lima always puts in a network card. | The design promised no network card. This gives the same, and each start tests it. |
| E5 | The gatekeeper keeps a diary with all that was typed and shown. | The design asked for it. It is a record like the mind's own, and never a log. |
| E6 | Lines in which it writes about its character are left out of the panel. | Its character is sealed. |

## Steps

- [x] **K1 The computer, without any network.** The desk, the gatekeeper, the machine, the
  thoughts before the screen, and a tab to read along.
- [x] **K2 The repository.** What it chooses to publish, after the gatekeeper's checks. It
  has a GitHub account of its own, `PipRep`, which Jérôme made for it on 24 December and which
  he alone signs in to. At his word ("Can't you just do it?") the repository
  `PipRep/pips-things` was made there, private and empty, with a deploy key for it alone. The
  gatekeeper has that key and never a password.
- [x] **K3 Reading.** Pages from the fixed list, as plain text and as a quotation.


## Ledger

| Step | State | Evidence |
| - | - | - |
| K1 | done, live since 24 December | 44 attempts to break out of the real machine, all in vain, and two reviews. [Record](../evidence/2026-12-24-computer/k1-computer.md) |
| K2 | done, live since 24 December | The key opens `pips-things` for writing. It may not write to `symbios`, which is public, and a private repository of Jérôme's does not exist for it. A push was tried with `--dry-run`: the first real one is the creature's own. [Record](../evidence/2026-12-24-computer/k1-computer.md#the-repository-and-reading) |
| K3 | done, live since 24 December | Six real pages and a search read well as text, and a site off the list is refused on the real machine. [Record](../evidence/2026-12-24-computer/k1-computer.md#the-repository-and-reading) |
