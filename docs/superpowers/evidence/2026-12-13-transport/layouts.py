"""Recreate the transport study from a Symbios checkout. Use an empty output directory.

These Go build overlays leave the installed layouts, schedules and seeds untouched.
The 600-day arms are diagnostics. Score only the standard 180-day comparisons.
"""
import json
from pathlib import Path
import sys

CASE = Path("cmd/worldlab/vegetation_cases.go").resolve()
BUILD = '''		if margin > 0 {
			origin := l.start.Volume.Origin
			origin.X -= float64(margin) * l.start.Volume.BlockMeters
			origin.Z -= float64(margin) * l.start.Volume.BlockMeters
			ex, err := newPlot("basins", 48+2*margin, 32, 32+2*margin, origin)
			if err != nil {
				return d, in, err
			}
			for z := -margin; z < 32+margin; z++ {
				for x := -margin; x < 48+margin; x++ {
					for y := 1; y < 32; y++ {
						ex.volume.Set(x+margin, y, z+margin, l.volume.At(max(0, min(47, x)), y, max(0, min(31, z))))
					}
				}
			}
			ex.entities = l.entities
			ex.manifest.Vegetation = l.manifest.Vegetation
			ex.manifest.Seed = l.manifest.Seed
			ex.start.Water, ex.start.Props, ex.start.Plants = l.start.Water, l.start.Props, l.start.Plants
			for i := range ex.start.Water {
				ex.start.Water[i].Anchor.X += margin
				ex.start.Water[i].Anchor.Z += margin
			}
			for i := range ex.start.Plants {
				ex.start.Plants[i].Support.X += margin
				ex.start.Plants[i].Support.Z += margin
			}
			for i := range ex.manifest.Vegetation.Founders {
				ex.manifest.Vegetation.Founders[i].Support.X += margin
				ex.manifest.Vegetation.Founders[i].Support.Z += margin
			}
			l = ex
		}
		if drain {
			for z := 15 + margin; z <= 16+margin; z++ {
				for x := 23 + margin; x <= 24+margin; x++ {
					for y := 5; y <= 7; y++ {
						l.set(x, y, z, "air")
					}
				}
			}
			l.water("wb_coast", "sea", 23+margin, 4, 15+margin, 2, 2, 375)
		}
'''
REGIONS = '''	case "forest-basins":
		for i, label := range []c.Slug{"gap", "reference"} {
			square(label, 2+margin, i*8+margin)
			for j := range regions[i].Supports {
				p := &regions[i].Supports[j]
				z := int(p.Z) - margin
				p.Y = int64(4 + max(0, max(10-z, z-21)+2)/3)
			}
		}
	case "forest-island":
		return forestRegions(d, s)'''


def replace(text, old, new):
    if text.count(old) != 1:
        raise ValueError(f"Expected the study version of {CASE} around {old!r}")
    return text.replace(old, new)


def overlay(out, name, margin, drain, days):
    source = CASE.read_text()
    marker = "const gardenDay"
    config = f"const margin = {margin}\nconst drain = {str(drain).lower()}\n"
    source = replace(source, marker, config + marker)
    end = "\t\td, err = l.build()\n\t\treturn d, in, err\n\t}\n\tsize := 32"
    source = replace(source, end, BUILD + end)
    choose = '\tcase "forest-island", "forest-basins":\n\t\treturn forestRegions(d, s)'
    source = replace(source, choose, REGIONS)
    if days != 180:
        source = replace(source, "180 * gardenDay", f"{days} * gardenDay")
    file = out / (name + ".go")
    file.write_text(source)
    (out / (name + ".json")).write_text(json.dumps({"Replace": {str(CASE): str(file)}}))


if __name__ == "__main__":
    dest = Path(sys.argv[1]).resolve()
    dest.mkdir(parents=True, exist_ok=False)
    for label, offset, outlet in [
        ("same", 0, False), ("outlet", 0, True), ("wide", 16, False), ("both", 16, True)
    ]:
        overlay(dest, label, offset, outlet, 180)
        if label in ("same", "both"):
            overlay(dest, label + "10", offset, outlet, 600)
