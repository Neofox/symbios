<script setup>
import PlantLife from './components/PlantLife.vue'
import NutrientCycle from './components/NutrientCycle.vue'
import Clip from './components/Clip.vue'
</script>

# Soil and plants

<p class="lede">Every plant on the island is an individual with an age, a stage, a bed and a store of nutrients. It needs light, water, warmth and the right soil. It competes with its neighbours for all of them. The creature can sow and water a bed. The same conditions decide whether a sown or windblown seed takes root.</p>

## Sowing a garden

Flax and wheat go into tilled soil. From within 1.5 m, the creature targets the air cell just above the bed to plant one seed. To [water it](/water#one-litre-at-a-time) it targets the solid support below. Each seed joins the soil’s seed bank. There is no visible stem until it germinates.

On the [workshop trip](/lab#replay-the-workshop), the creature sowed two flax seeds and one wheat seed and gave each bed a litre of water. The beds are a strip of tilled soil on the kitchen garden's knoll. All three sprouted at tick **3,117,000**, on spring day 7, and matured at **6,087,000**, on the morning of day 14. The creature harvested them two hours later.

| Plant | Harvest tick | What it supplied |
| --- | ---: | --- |
| Flax `scn_001428` | 6,126,767 | Three fibre for the [loom](/recipes#thread) |
| Flax `scn_001429` | 6,126,798 | Three more fibre |
| Wheat `scn_001430` | 6,126,829 | Three grain, one milled into [flour](/recipes#flour) |

The creature had already used the wild flax for rope and left the wild wheat standing. The fibre and grain above came from its own garden. See the [harvest record](/source/docs/superpowers/evidence/2026-12-15-w6/trip.md.txt) for each bed and its payments.

## A plant’s life

Each species moves through the same stages: seed, sprout, young, mature, fruiting and withered. Each stage sets how tall the plant is, how much shade it casts and what it needs. Pick a species to see its profile as installed.

<PlantLife />

A plant only advances when conditions suit it. Too little light, water or warmth, or too much flooding, makes it stressed. A stressed plant grows slowly, and one stressed for too long dies and becomes litter.

## A cleared grove grows back

<Clip src="/media/grove.mp4" poster="/media/grove.jpg" alt="A small plot beside two oaks, seen every few days over half a year. Seedlings appear in the clearing and grow.">

A clearing beside two oaks in World Lab (`-case grove -arm both -seed 20261208`). Seeds come from the soil bank and from the parents. One frame every three days for half a simulated year.

</Clip>

## Roots compete

Plants in the same root zone share its water and nutrients. Each soil step, every plant asks for what its stage needs and the zone divides what it has. A tall crown shades shorter plants and cuts the light they get. A seed can only sprout on a free bed with room for its footprint, so a crowded bed can hold a seed for a long time.

## The nutrient cycle

<NutrientCycle />

The cycle is local: a nutrient unit stays on its bed unless a seed carries it away. On sloping ground, more seeds fall downhill than uphill, and some leave the map. Over many years high ground loses nutrients. The [roadmap](/roadmap#why-the-basins-no-longer-count) shows how much.

## Winter

Each species carries winter traits, on the island and in the [seasons lab](/weather#four-seasons).

- **Perennials sleep.** Trees, berries and shrubs go dormant when the days are short and the air has turned cool. A dormant plant does not grow, fruit or drop seed, and it asks for no water or nutrients. Frost does not harm it unless the soil gets colder than its species’ frost limit: −30 °C for trees, −25 °C for berries and shrubs. Its age keeps counting.
- **They wake in spring,** once the days are getting longer and the soil has stayed at 5 °C or warmer for a whole day.
- **Broadleaf trees go bare.** Oak, maple, birch, apple, the round tree and plum are bare exactly while they are dormant, and a bare crown lets most of the light through. Pine stays green.
- **The mushroom needs no light.** It grows wherever the moisture and temperature suit it, even in deep shade under two crowns.
- **Annuals and the mushroom die in the cold** and return from seed and spores. Their seed lasts 90 days, long enough to wait from summer to the next spring. Seed on frozen ground does not sprout.

In the seasons lab, over three years on each of five climates, no perennial died of cold and none starved while dormant. Every broadleaf tree was bare by the last day of autumn and in leaf by summer day 7. Each annual sprouted again in the first two weeks of every spring, and the mushrooms fruited every year. The [release review](/source/docs/reviews/2026-12-17-four-seasons.md.txt) has the figures.

The island passed the same tests over three years on five climates after its [redesign](/source/docs/reviews/2026-12-18-island-redesign.md.txt). All 14 species lived through every year. Each annual and the mushroom sprouted 23–85 times in each spring, in places at least 94 m apart. Berry bushes are the thinnest: they kept 73–89% of their adults from the end of year 2 to the end of year 3.

## Soils

What a surface can hold for roots, as installed. Rates are per simulated hour.

<!--@include: ./.generated/soils.md-->

Stone and other surfaces without capacity can carry surface water but feed no roots. Every species and the products it yields are listed under [world settings](/world#scenery-yields).

<!-- sources:internal/world/vegetation.go internal/world/allocation.go internal/world/soil.go internal/world/dormancy.go docs/adr/0015-vegetation.md docs/adr/0022-four-seasons.md docs/adr/0023-island-redesign.md docs/superpowers/specs/2026-12-12-world-4-vegetation-design.md docs/superpowers/specs/2026-12-13-world-4-1-nutrients.md -->
