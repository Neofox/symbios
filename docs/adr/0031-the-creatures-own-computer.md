# ADR 0031: The creature's own computer

**Status:** Accepted. Jérôme approved the
[design](../superpowers/specs/2026-12-23-creature-computer-design.md) with its four
proposals on 24 December 2026. **Extends:** [ADR 0009](0009-security-baseline.md),
[ADR 0028](0028-a-mind-outside-the-world.md).

## Context

The creature is to have a computer: to write, to try out programs, later to keep a
repository and to read a little of the internet. What it types are the words of a
language model, and later it will read what strangers wrote. So the computer is
treated as if somebody hostile sat at it.

## Decision

- **To the world it is a desk.** `furniture.terminal` stands in the cottage
  (`ent_terminal`) and can be rested at. The kernel has no action, event or state for the
  computer. A replay of the world needs none.
- **The mind types.** While it sits there, its small thoughts are about the screen alone
  (`internal/mind/desk.go`), with instructions and an answer format of their own
  (`DeskDraft`). One thought gives one thing: run a command, write a file, read one, or get
  up. What the screen shows is one more input of the mind, saved before it is lived, so a
  life can be lived again without the computer.
- **A gatekeeper stands in between** (`cmd/gatekeeper`), a program of its own. It listens
  on this computer only, takes a key, and does one `DeskRequest` after the other. It
  counts them, keeps a diary of everything typed and shown (ten files of 20 MB, then the
  oldest goes), does nothing twice, also after a restart, and passes
  on only plain text of limited length. It believes nothing that the machine says.
- **The machine is a virtual one**: Debian 13 in Lima, with one processor, 1 GB of memory
  and a home of 1 GB on a disk of its own. No folder is shared with it.
- **It has no network.** Lima always puts a network card into a machine, and what comes
  out of it ends in Lima's own program on the Mac. So that program runs behind a fence of
  macOS (`guest/fence.sb`): it may open no connection and read none of its owner's files.
  Inside, each command also runs in a room without any network device. The fence holds for
  as long as the machine runs: macOS says so of the running program when it is asked, and
  the same machine started without the fence reached the router and the internet at once.
- **Every command runs in a room of its own**, as a user without rights: 20 seconds, 600 MB,
  64 processes, no way to other files, programs, devices or rights. What it starts ends
  with it.
- **The gatekeeper asks macOS for the fence and tries every way out each time it starts**,
  as the machine's administrator: to this Mac, the router, the internet, and name servers. If one leads
  anywhere it does not serve. `TestBreakingOut` tries many more, as the creature.

## The standing permission

ADR 0009 asks a person to approve each use of the network and each publication. Jérôme
gave one standing permission instead, for two narrow ways and nothing else:

1. pushing to the creature's one repository, private at first, after the gatekeeper's
   checks;
2. reading pages from a fixed list of sites, as text.

The rule stays as it is for everything else. Both are off until they are set up, and the
machine itself has no part in either: the gatekeeper does them.

- **The repository** (`internal/gatekeeper/repository.go`). `publish` takes the folder
  `public` of the creature's home. The gatekeeper refuses names that are not plain (so no
  workflow and nothing of git's own), files over 1 MB, more than 50 changes at once, and
  anything that looks like a key, a mail address or an address of the network at home. It
  commits as the creature and pushes to `main`, never by force, with a deploy key that opens
  that one repository and a list of GitHub's own host keys. What somebody else puts there
  stays. 20 times a day at most.
- **Reading** (`internal/gatekeeper/reading.go`). `open` fetches one page of the list: the
  Wikipedias and their sisters, Wikimedia Commons, Project Gutenberg, and the documentation
  of Python and of the web at MDN. Only `https`, only `GET`, no query, no cookie, no redirect off the list, and no address inside the house, whatever a
  name says. A search of a wiki goes to the interface that Wikimedia has for programs, with
  the words searched for and nothing else. It becomes plain text, is shown as what strangers wrote, and lands as a file in
  its home. 40 pages a day at most.

The search for keys is a net below, and no wall: a key written in another way would pass
it. The wall is that no key ever gets into the machine, and that only the folder `public`
leaves it.

What could still go wrong there: the address of a page can carry some words out to a site
of the list, which sees them in its log. And a page can try to talk the creature into
something. All it could talk it into is what the creature may do anyway.

## Consequences

- Protocol 9.9.0: `DeskDraft`, `DeskRequest`, `DeskReply`, the panel's `desk`, and the
  desk in the cottage. Worlds from before need a fresh store.
- It works on a Mac with Lima. Elsewhere, and without a gatekeeper, the screen stays dark,
  the creature notices and does something else.
- The creature's files live in the machine's disk (`SYMBIOS_DESK_DIR`). Whoever deletes
  that directory deletes them.
- An update of Debian needs a network, so it means making the machine anew and carrying
  the home over.
- What it types about its character is left out of the panel, as everywhere. The diary
  and the machine hold it, and they are not for reading in passing.

## Alternatives

- **A container.** It shares the Mac's virtual kernel with everything else that runs in
  Docker. One fault there and it is out.
- **A virtual machine without any network card,** made with Apple's own framework. It
  would need a program of ours to run it. The fence gives the same with Lima, and is
  tested at each start.
- **An action of the world for typing.** The world would then carry what a computer says in
  its log, and a replay would depend on it.
