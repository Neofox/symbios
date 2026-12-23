# The creature's own computer

Proposed on 23 December 2026, approved by Jérôme on 24 December with all four
proposals below ("you can then go with the design and Lima").

> "I also want him to have a github repo he can use maybe even an internet access
> (through a virtual computer?)"

## What it would be like

A terminal stands in the cottage. The creature can sit down at it, as it goes to the
letter box or its bed. While it sits there it works on a computer of its own: it writes
programs, stories and pages, runs them, keeps files from one day to the next, reads
something on the internet, and puts what it likes into its repository. Its body stays on
the chair, and when it is hungry for daylight it gets up again. Whoever watches sees it
typing, and can read along in a tab of the panel.

It would not be told what to do there. It would find out what the thing is for, as with
the kiln.

## What it must never reach

The creature's thoughts are the words of a language model, and what it reads on the
internet may be written to mislead one. So nothing it does there may matter to anybody
else:

- not this Mac: no shared folder, no running program, no keychain, no Docker
- not the home network: no other device, not the runtime, not the databases
- no key of Jérôme's: not OpenAI's, not GitHub's, not the creature's own
- no payment, no account, no message to anybody, no post on a website
- not its own mind, its memories or the rules of its world

## How

```
 the island            this Mac                                 outside
 ─────────             ────────────────────────────             ───────────────
 terminal  ──sits──▶   gatekeeper  ──one command at a time──▶   virtual computer
                          │  ▲                                  (no network at all)
                          │  └── its files, as text and numbers
                          ├── pushes, after checks ──────────▶  its one repository
                          └── reads pages from a list ───────▶  Wikipedia, …
```

**The virtual computer has no network.** It is a small Linux with a disk of its own:
one processor, 1 GB of memory, 5 GB of disk, no graphics. It can be thrown away and made
again from its disk. It is kept apart twice: it is a real virtual machine and not only a
container, and it has no network card.

**A gatekeeper stands in between.** It is a small program of ours. The creature's mind
asks it for four things: run a command, read or write a file, fetch a page, save its work
to the repository. It counts, limits and writes down all of it. Only the gatekeeper has
the key for the repository, and only the gatekeeper can fetch a page. The creature never
sees either.

**The repository.** One, for the creature alone. The gatekeeper commits as the creature
and pushes with a key that opens this repository and nothing else. Before each push it
looks for anything like a key or an address, for files over 1 MB, and for more than 50
changes at once. It cannot delete the repository, change its settings, run workflows
there or touch another one.

**The internet.** Reading only. The gatekeeper fetches a page from a list of sites, turns
it into plain text and hands that over as a quotation. No forms, no log-ins, no
downloads that run, no links outside the list, 40 pages a day at most. What it reads is
somebody's words, like a letter, and never an instruction.

**The cost.** An hour at the computer is about 60 everyday thoughts on Luna, some 3 to 5
cents. One hour an island day keeps it below $5 a month.

## What Jérôme decided

All four as proposed, on 24 December 2026.

1. **Private or public?** *Proposal: private at first.* Jérôme sees everything, nobody
   else does, and he can open it any day. Public from the start is more exciting, but
   whatever it writes is out at once, under an account of his.
2. **How much internet?** *Proposal: reading from a list:* Wikipedia, Wikimedia, Project
   Gutenberg, and the documentation of Python and the web. The alternatives are no
   internet at first, or reading any public page. With any page, the risk that a text
   steers it is much larger, though it still could not send anything out.
3. **Where does the computer run?** *Proposal: on this Mac,* as a virtual machine with
   Lima (free, `brew install lima`, 1 GB of memory while it runs). The alternative is a
   rented one in the cloud: nothing of it is in the house then, and it costs a few
   dollars a month and one more account.
4. **A standing permission.** Today the project's own rule says that a person approves
   each use of the internet and each publication
   ([ADR 0009](../../adr/0009-security-baseline.md)). With that the creature could not
   work alone. *Proposal:* an exception for these two narrow ways only, written down as a
   decision of his: pushing to its one repository, and reading from the list.

Two steps are left that only he can take, because they are about his accounts: making the repository,
and making the key that opens only that one.

## In which order

1. **The computer without any network,** with files that stay, a tab to read along, and
   the terminal in the cottage. It is useful at once and carries the least risk.
2. **The repository,** with the gatekeeper's checks.
3. **Reading.** Last, because it brings strangers' words in.

Each step ends with a test that tries to break out: to reach the Mac, the home network, a
key, a site that is not on the list, and another repository. Nothing goes live before
those attempts fail.
