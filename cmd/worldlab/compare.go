package main

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	c "symbios/generated/go/contracts"
)

// A cut can split an override in the middle of a soil interval. Compare the
// effective forcing without rewriting either recording's frozen input list.
func effectiveRain(in []c.LabRainInterval) []c.LabRainInterval {
	ordered := slices.Clone(in)
	slices.SortFunc(ordered, func(a, b c.LabRainInterval) int {
		return cmp.Or(cmp.Compare(a.Region, b.Region), cmp.Compare(a.StartTick, b.StartTick))
	})
	out := make([]c.LabRainInterval, 0, len(in))
	for _, x := range ordered {
		if n := len(out); n > 0 {
			prev := &out[n-1]
			if prev.Region == x.Region && prev.EndTick == x.StartTick && prev.MmPerHour == x.MmPerHour {
				prev.EndTick = x.EndTick
				continue
			}
		}
		out = append(out, x)
	}
	return out
}

// Compare physical inputs and common, post-admission boundaries. Different
// experiment labels and sampling plans are allowed to describe the same run.
func compareEvidence(a, b c.LabRun, exact bool) c.LabComparison {
	d := c.LabComparison{LeftDigest: a.RunDigest, RightDigest: b.RunDigest, Exact: exact, Differences: []string{}}
	for _, pair := range []struct {
		name string
		x, y any
	}{
		{"protocol", a.ProtocolVersion, b.ProtocolVersion}, {"checkpoint", a.CheckpointVersion, b.CheckpointVersion},
		{"bundle", a.BundleID, b.BundleID}, {"entities", a.EntitiesDigest, b.EntitiesDigest},
		{"seed", a.Key.Seed, b.Key.Seed}, {"clock", a.Clock, b.Clock}, {"schedule", a.Schedule, b.Schedule},
		{"duration", a.DurationTicks, b.DurationTicks}, {"commands", a.Commands, b.Commands}, {"rain", effectiveRain(a.Rain), effectiveRain(b.Rain)},
	} {
		if !reflect.DeepEqual(pair.x, pair.y) {
			d.Differences = append(d.Differences, pair.name)
		}
	}
	var last c.Tick
	for i, j := 0, 0; i < len(a.Checkpoints) && j < len(b.Checkpoints); {
		l, r := a.Checkpoints[i], b.Checkpoints[j]
		if l.Tick < r.Tick {
			i++
			continue
		}
		if l.Tick > r.Tick {
			j++
			continue
		}
		component := ""
		switch {
		case l.Hash != r.Hash:
			component = "state"
		case l.EventCursor != r.EventCursor:
			component = "cursor"
		case a.CumulativeEventDigests[i] != b.CumulativeEventDigests[j]:
			component = "events"
		case a.Trace != nil && b.Trace != nil && *a.Trace == *b.Trace && a.CumulativeLineageDigests[i] != b.CumulativeLineageDigests[j]:
			component = "lineage"
		}
		if component != "" {
			d.FirstDifference = &c.LabDifference{StartTick: last, EndTick: l.Tick, Component: component}
			break
		}
		last = l.Tick
		i++
		j++
	}
	d.Equal = len(d.Differences) == 0 && d.FirstDifference == nil
	return d
}

func compareRuns(left, right string, exact bool) (c.LabComparison, error) {
	_, a, err := loadRun(left)
	if err != nil {
		return c.LabComparison{}, err
	}
	_, b, err := loadRun(right)
	if err != nil {
		return c.LabComparison{}, err
	}
	return compareEvidence(a, b, exact), nil
}

// Join by time, site and full support. Condition follows a particular plant,
// while cumulative uptake belongs to the bed. Preserve gaps and input order.
func comparisonPoints(t c.Tick, a, b *c.LabHistorySample) []c.LabComparisonPoint {
	type readingKey struct {
		subject, metric, unit string
		hasSupport            bool
		pos                   c.BlockPos
		species               c.Slug
		owner                 c.PlantKey
	}
	idx := map[readingKey]int{}
	var rows []c.LabComparisonPoint
	for side, s := range []*c.LabHistorySample{a, b} {
		if s == nil {
			continue
		}
		put := func(site *c.LabHistorySite, metric, unit string, v int64) {
			k := readingKey{subject: "world", metric: metric, unit: unit}
			var pos *c.BlockPos
			if site != nil {
				k.subject, k.hasSupport, k.pos = site.Name, true, site.Support
				pos = &site.Support
				if metric == "condition" {
					k.species, k.owner = site.Plant.Species, site.Plant.OwnerID
				}
			}
			i, ok := idx[k]
			if !ok {
				i = len(rows)
				idx[k] = i
				rows = append(rows, c.LabComparisonPoint{Tick: t, Subject: k.subject, Support: pos, Metric: metric, Unit: unit})
			}
			if side == 0 {
				rows[i].Left = new(float64(v))
			} else {
				rows[i].Right = new(float64(v))
			}
		}
		put(nil, "soil", "mL", s.Water.SoilMl)
		put(nil, "groundwater", "mL", s.Water.GroundwaterMl)
		put(nil, "drainage", "mL", s.Water.DrainageMl)
		put(nil, "infiltration", "mL", s.Water.InfiltrationMl)
		put(nil, "biomass", "units", s.Biomass)
		put(nil, "population", "plants", s.Abundance)
		for _, v := range s.Sites {
			if v.Sample == nil {
				continue
			}
			put(&v, "depth", "mm", v.Sample.DepthMm)
			put(&v, "film", "mL", v.Sample.FilmMl)
			if soil := v.Sample.Soil; soil != nil {
				put(&v, "water", "mL", soil.WaterMl)
				put(&v, "moisture", "permille", soil.MoisturePermille)
				put(&v, "nutrients", "units", soil.Nutrients)
			}
			if v.Plant != nil {
				put(&v, "condition", "permille", v.Plant.ConditionPermille)
			}
			if v.UptakeMl != nil {
				put(&v, "uptake", "mL", *v.UptakeMl)
			}
		}
	}
	return rows
}

func historyPairs(left, right string, visit func(c.Tick, *c.LabHistorySample, *c.LabHistorySample) error) error {
	stream := func(dir string) iter.Seq2[*c.LabHistorySample, error] {
		return func(yield func(*c.LabHistorySample, error) bool) {
			err := walkHistory(dir, func(s c.LabHistorySample) error {
				if !yield(&s, nil) {
					return io.EOF
				}
				return nil
			})
			if err != nil && !errors.Is(err, io.EOF) {
				yield(nil, err)
			}
		}
	}
	nextA, stopA := iter.Pull2(stream(left))
	defer stopA()
	nextB, stopB := iter.Pull2(stream(right))
	defer stopB()
	a, ea, _ := nextA()
	b, eb, _ := nextB()
	for a != nil || b != nil {
		if err := errors.Join(ea, eb); err != nil {
			return err
		}
		switch {
		case b == nil || a != nil && a.Tick < b.Tick:
			if err := visit(a.Tick, a, nil); err != nil {
				return err
			}
			a, ea, _ = nextA()
		case a == nil || b.Tick < a.Tick:
			if err := visit(b.Tick, nil, b); err != nil {
				return err
			}
			b, eb, _ = nextB()
		default:
			if err := visit(a.Tick, a, b); err != nil {
				return err
			}
			a, ea, _ = nextA()
			b, eb, _ = nextB()
		}
	}
	return errors.Join(ea, eb)
}

func writeComparison(left, right, out string, exact bool) (c.LabComparison, error) {
	d, err := compareRuns(left, right, exact)
	if err != nil {
		return d, err
	}
	if err = os.Mkdir(out, 0700); err != nil {
		return d, err
	}
	const name = "series.jsonl"
	f, err := os.OpenFile(filepath.Join(out, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return d, err
	}
	h := sha256.New()
	w := bufio.NewWriter(io.MultiWriter(f, h))
	err = historyPairs(left, right, func(t c.Tick, a, b *c.LabHistorySample) error {
		for _, row := range comparisonPoints(t, a, b) {
			raw, e := c.Encode(row)
			if e != nil {
				return e
			}
			if _, e = w.Write(append(raw, '\n')); e != nil {
				return e
			}
		}
		return nil
	})
	if err = errors.Join(err, w.Flush(), f.Close()); err != nil {
		return d, err
	}
	d.Series = &c.LabFileDigest{File: name, Digest: c.LabDigest(fmt.Sprintf("%x", h.Sum(nil)))}
	raw, err := c.Encode(d)
	if err != nil {
		return d, err
	}
	return d, writeEvidence(filepath.Join(out, "comparison.json"), append(raw, '\n'))
}
