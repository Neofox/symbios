# Genesis Island · Mushroom glade drainage

Genesis Island originally had an authored highland hollow. The [basins](../../reviews/2026-12-13-transport.md) are separate World Lab inputs. Keep them intact. Use the already observed 20261208 weather history, starting from the unedited island at `5728b91`.

## Design and checks

- [x] Reproduce the trap on the exported blocks. Check the glade to the east at face resolution. The original floor is at y = 3 m. Its lowest escape is over a shelf at y = 5 m. Avoid cutting an artificial trench through the much higher western forest.
- [x] Make the hollow a terrace below its forest shoulders with a natural step down to that shelf. Retain the moss, trails, landmark footprints, existing water and opening populations. No new liquid inputs, programmed drains, altered plant laws or forced succession.
- [x] Regenerate the island and derived stream fixtures. Verify that changes stay local and the bundle is internally consistent. Existing saves stay with their original bundle.
- [x] Compare the same ten years on both maps through the production kernel. Record daily flood exposure relative to initially dry soil, downstream exposure, deaths, stocks and capacity denials. Check the original 15 days against the archived pilot. Count the entire run even if the ecology changes unexpectedly. Keep the W4 gate and held-out seeds untouched.
- [x] Run CI with PostgreSQL, the asset checks, stream checks, web and field guide builds. Review the complete diff, evidence and compatibility notes.

The drainage decision depends on measured flood duration and extent, including displaced water. No particular population size, survivor, shape of the forest or distribution of species is a target.

[Findings and reproduction](../../reviews/2026-12-13-glade.md) · [Daily measurements](../evidence/2026-12-13-glade/daily.csv)
