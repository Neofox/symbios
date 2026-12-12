package main

import (
	"encoding/csv"
	"errors"
	"os"
	"strings"

	c "symbios/generated/go/contracts"
)

// Diagnostic CSV, separate from the signed-off input matrix. Preserve any
// rows written before an error. Only exit status zero certifies a full run.
func writeVerification(dir, path string) error {
	f, err := os.OpenFile(path, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	err = w.Write(strings.Fields("case arm tick day region species living mass totalMass richness seeds births immigrants extinctions establishedGlobal overlapGlobal globalShareDays gapPioneerMass gapTreeMass gapMass treeFaces freshTreeFaces floodedFaces pioneerDays treeDays canopyDays"))
	if err == nil {
		err = verifyExperiment(dir, w)
	}
	w.Flush()
	return errors.Join(err, w.Error(), f.Close())
}

// A new zero is a local loss even if another immigrant arrives before
// tomorrow. Birth and immigration counts are cumulative. Majority and
// canopy durations end on this row and reset immediately after a break.
func (a *inspection) writeDay(s c.LabVegetationSample, cns census, g gapDay, d c.Tick) error {
	p, b := a.proof, &a.receipts
	for _, r := range s.Regions {
		var total, richness int64
		mass := make(map[c.Slug]int64, len(r.Species))
		for _, sp := range r.Species {
			if b.living[populationKey{r.Region, sp.Species}] > 0 {
				richness++
			}
			for _, st := range sp.Stages {
				if st.Stage != "seed" && st.Stage != "withered" {
					mass[sp.Species] += st.Biomass
					total += st.Biomass
				}
			}
		}
		for _, sp := range r.Species {
			k := populationKey{r.Region, sp.Species}
			if err := a.daily.Write(row(a.report.Experiment.CaseID, a.report.Experiment.Arm, s.Tick, d, r.Region, sp.Species, b.living[k], mass[sp.Species], total, richness, sp.Seeds, sp.Births, b.immigrants[k], b.extinctions[k], cns.established[sp.Species], p.overlap[sp.Species], p.shares[sp.Species], g.pioneer, g.tree, g.total, g.crowns, g.fresh, g.flood, p.pioneer.consecutive, p.tree.consecutive, p.canopy.consecutive)); err != nil {
				return err
			}
		}
	}
	return nil
}
