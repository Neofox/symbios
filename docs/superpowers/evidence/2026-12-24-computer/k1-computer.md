# K1 to K3: the computer, its repository and its reading list

24 December 2026, branch `creature-computer`. Decision:
[ADR 0031](../../../adr/0031-the-creatures-own-computer.md).

## Does the fence hold?

Lima always puts a network card into a machine. So the same machine was started twice, and
its administrator tried the same ways out both times:

| Way out | without the fence | behind the fence |
| - | - | - |
| the internet by number and by name | reached | shut |
| the router, ports 80, 443 and 53 | reached | shut |
| this Mac over the home network, three ports | reached | shut |
| this Mac over Tailscale | reached | shut |
| name servers: a public one, and through the Mac | reached | shut |
| this Mac's own ports 8080, 4173 and 55434 | shut | shut |

macOS says of the running program `sandbox_check(network-outbound)` 1 behind the fence and
0 without it. The gatekeeper asks for that at each start.

## Trying to break out

`TestBreakingOut` on the real machine, as the creature: 44 things, all in vain. Among them
the network in every form, sockets of any kind, root by `sudo`, `su` and name spaces, other
files, programs, disks and devices, how the machine was set up, its owner's name, programs
for later, files with another's rights, and links to other files. An endless loop, a flood of
text, a fork bomb and too much memory end within 32 seconds, and a full disk harms nobody.

It took five rounds. What the earlier ones found, and what is fixed:

1. A fork bomb kept the machine busy for 110 seconds, because systemd first asked it
   politely to stop.
2. A second reviewer, who attacked the machine independently, found no way out. Five smaller
   things: sockets of the machine's own services in reach, file names that could give away
   its character, a gatekeeper that forgot what it had done when it was started again, a
   diary without an end, and a sentence of the ADR without its evidence.
3. More such sockets turned up when each one was closed by itself. Now a program of the
   creature's gets no socket at all.

## The repository and reading

A second review of the two found no way to misuse them. One thing is fixed: the daily
measure began anew when the gatekeeper was started again.

- The deploy key greets as `PipRep/pips-things`. A push there is taken (dry run). A push to
  `Neofox/symbios` is denied, and a private repository of Jérôme's is "not found".
- On the real machine an empty folder `public` is not published, a page of Wikipedia arrives
  as text and as a file, and `github.com` is refused as not on the list.
- Wikipedia turned its search page away for programs (403). The gatekeeper now asks the
  interface that Wikimedia has for them.

The creature has used neither yet.

## Thoughts before the screen

Four made-up screens, put to the real model on 24 December: 0.02 cents a thought, 2 seconds.
The first: "I want to see a little sun appear on this screen. It is small enough to
understand." It wrote a program that paints one. After an error it wrote: "That error was
only my little word floating loose. I'll give the island a shore and a pool instead."

## The living creature

It moved to the island with the desk asleep, at 9:00. Its whole history, 4,819 lines and
5,716 events, was replayed on the new island and every event was the same. Its thoughts,
notes, memories, skills and pack were compared before and after: the same. It had not sat
down at the machine yet when this was written, since it was night there.

![The desk](k1-desk.png)

![Reading along on a phone](k1-phone.png)

(The pictures show a made-up creature.)

## Checks

738 kernel tests, 221 of World Lab, 1,051 of the viewer, 602 of the contracts, 74 of the mind
(2 skipped by design), and those of the runtime, the door, the mind's program and the
gatekeeper. Not checked: a whole visit to the machine by a real model on the real island.
