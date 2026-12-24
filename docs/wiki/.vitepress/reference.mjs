import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'

const worldFile = 'worlds/island/manifest.json'
const assetFile = 'assets/runtime/manifest.json'
const replayFile = 'contracts/v1/fixtures/streams/breach-the-lake.jsonl'
const resilience = [
  ['docs/reviews/2026-12-21-buildings.md', 'Block world plan 6 review: a home of blocks, ladders and what to watch'],
  ['docs/adr/0025-buildings-ladders-pick-up.md', 'Stamped templates, ladders, pick_up, no cutaway and known limits'],
  ['docs/adr/0026-light-and-sky.md', 'Clouds from the world’s weather, and lamps that light a room but not its walls’ far side'],
  ['docs/adr/0027-animals.md', 'Animals: what they do, what they leave alone, and versions'],
  ['docs/superpowers/evidence/2026-12-21-plan6/gate.md', 'The eight gates of plan 6 and their results'],
  ['docs/superpowers/evidence/2026-12-21-plan6/home.md', 'The home trip: eight milestones from the bed to the roof'],
  ['docs/superpowers/evidence/2026-12-21-plan6/look.md', 'The look check, the pictures and the creature’s movements'],
  ['docs/superpowers/evidence/2026-12-23-plan7/look.md', 'Light and sky: pictures and what they cost to draw'],
  ['docs/superpowers/plans/2026-12-21-block-world-6-buildings.md', 'Block world plan 6 implementation plan'],
  ['docs/superpowers/specs/2026-12-21-block-world-6-buildings-design.md', 'Block world plan 6 design: buildings and nature'],
  ['docs/reviews/2026-12-20-world-lab.md', 'W7 field comparisons, material measurements and partial checks'],
  ['docs/adr/0024-world-lab.md', 'World Lab recording and replay boundaries'],
  ['docs/superpowers/plans/2026-12-20-world-7-lab.md', 'World Lab execution plan and ledger'],
  ['docs/superpowers/specs/2026-12-20-world-7-lab-design.md', 'World Lab experiment design'],
  ['docs/superpowers/evidence/2026-12-20-w7/bounded.json', 'W7 results for 144 trajectories up to ten simulated days'],
  ['docs/reviews/2026-12-18-island-redesign.md', 'W2.2 review: the redesigned island on five climates and a held-out one'],
  ['docs/adr/0023-island-redesign.md', 'The four-season island, baseflow, transpiration, land sheets and the island gate'],
  ['docs/superpowers/evidence/2026-12-18-island/gate.md', 'Island gate margins on six climates and where the island dries in summer'],
  ['docs/superpowers/evidence/2026-12-18-island/calibration.md', 'Island water screens, the sheet drain and the runoff router fix'],
  ['docs/superpowers/plans/2026-12-17-island-redesign.md', 'Island redesign implementation plan and ledger'],
  ['docs/superpowers/specs/2026-12-17-island-redesign-design.md', 'Island redesign design: same places, new shapes and the water balance'],
  ['docs/superpowers/evidence/2026-12-15-w6/make_index.py', 'Rebuild the workshop action index from a recorded trial'],
  ['docs/reviews/2026-12-17-four-seasons.md', 'W2.1 release review: four seasons on five climates and a held-out one'],
  ['docs/adr/0022-four-seasons.md', 'Climate law 2, winter physics, the seasons lab and its gate'],
  ['docs/superpowers/evidence/2026-12-17-w2-1/release.md', 'Seasons release runs, identities and where to seek in the viewer'],
  ['docs/superpowers/evidence/2026-12-17-w2-1/gate.csv', 'Every gate figure for the five climates and the held-out one'],
  ['docs/superpowers/evidence/2026-12-17-w2-1/island.md', 'The installed island under W2.1: the same weather and workshop trip'],
  ['docs/superpowers/plans/2026-12-17-world-2-1-four-seasons.md', 'W2.1 implementation plan and ledger'],
  ['docs/superpowers/specs/2026-12-17-world-2-1-four-seasons-design.md', 'W2.1 design: four seasons, snow, ice, frozen ground and winter dormancy'],
  ['docs/reviews/2026-12-15-workshop.md', 'Workshop release decision and checks for all fourteen chains'],
  ['docs/superpowers/evidence/2026-12-15-w6/trip.md', 'All fourteen workshop chains from spawn and how to replay them'],
  ['docs/superpowers/evidence/2026-12-15-w6/chains.csv', 'Workshop payments and results for each command'],
  ['docs/superpowers/evidence/2026-12-15-w6/viewer.md', 'Watch a batch from load to pickup and compare two viewers'],
  ['docs/superpowers/evidence/2026-12-15-w6/performance.md', 'Workshop costs and matched forest days'],
  ['docs/adr/0020-workshop.md', 'Station jobs and checkpoint 16'],
  ['docs/superpowers/evidence/2026-12-15-checkpoint-15/replay.md', 'Three years of daily restarts in World Lab'],
  ['docs/superpowers/evidence/2026-12-15-checkpoint-15/days.csv', 'Daily state hashes, cursors and checkpoint sizes'],
  ['docs/superpowers/evidence/2026-12-15-pre-w6/crop-days.csv', 'Crop populations and seed banks by day'],
  ['docs/adr/0019-checkpoint-15.md', 'Checkpoint 15 encoding and recovery rules'],
  ['docs/superpowers/evidence/2026-12-15-checkpoint-15/stores.md', 'File store measurements and the two walks resumed from checkpoint 15'],
  ['docs/superpowers/evidence/2026-12-15-checkpoint-15/testdata/resume_test.go', 'Check World Lab resume digests against both save formats'],
  ['docs/superpowers/evidence/2026-12-15-pre-w6/persistence.md', 'Three years of island observations and the loss of all four crops by day 74'],
  ['docs/superpowers/evidence/2026-12-15-pre-w6/walk.md', 'Six ingredients in one walk, inventory gains and restart evidence'],
  ['docs/superpowers/evidence/2026-12-15-pre-w6/walk.jsonl', 'Ten commands from spawn to the last harvest'],
  ['docs/adr/0018-pre-w6.md', 'Building in sight, harvest timing and the pre-W6 island'],
  ['docs/reviews/2026-12-14-ground-comparison.md', 'W5 basin comparison across five climates and the birch that seeded a clearing'],
  ['docs/reviews/2026-12-14-geology.md', 'W5 geology settings, witnessed digs and recovery checks'],
  ['docs/superpowers/evidence/2026-12-14-w5/benchmarks.csv', '84 benchmark samples before and after W5'],
  ['docs/superpowers/evidence/2026-12-14-w5/scarcity.md', 'Two years of twig harvests and depleted seams'],
  ['docs/superpowers/evidence/2026-12-14-w5/scarcity.csv', 'All 120 daily harvest attempts'],
  ['docs/superpowers/specs/2026-12-14-world-5-geology-design.md', 'W5 ground layers, finite deposits and gathering design'],
  ['docs/reviews/2026-12-14-basins.md', 'Basin succession with and without an outlet under liquid law 8'],
  ['docs/superpowers/evidence/2026-12-14-basins.csv', 'Ten matched basin runs and verification results'],
  ['docs/reviews/2026-12-14-routing.md', 'Faster surface routing'],
  ['docs/superpowers/evidence/2026-12-14-routing/island.csv', 'Five island days with matching events, state and work counts'],
  ['docs/superpowers/evidence/2026-12-14-routing/bench.csv', 'Surface search, balancing and catchment timings'],
  ['docs/superpowers/evidence/2026-12-14-routing/testdata/route_test.go', 'Compare World Lab replays across routing builds'],
  ['docs/superpowers/evidence/2026-12-14-routing/testdata/cross_test.go', 'Exchange checkpoints midway through a flat search'],
  ['docs/reviews/2026-12-13-shallow.md', 'Shallow pools and the first wet season'],
  ['docs/superpowers/evidence/2026-12-13-shallow/daily.csv', 'Daily island measurements through one wet season'],
  ['docs/superpowers/evidence/2026-12-13-shallow/outlets.csv', 'Flooded soil by outlet and groundwater level'],
  ['docs/superpowers/evidence/2026-12-13-shallow/crossings.csv', 'Day 30 to 39 replay and changes at the flood threshold'],
  ['docs/superpowers/evidence/2026-12-13-shallow/testdata/shallow_test.go', 'Reproduce the shallow pool and excavation experiments'],
  ['docs/superpowers/evidence/2026-12-13-shallow/testdata/wet_test.go', 'Reproduce the wet season with World Lab'],
  ['docs/superpowers/evidence/2026-12-13-shallow/testdata/outlets_test.go', 'Inspect the pools in each saved snapshot'],
  ['docs/reviews/2026-12-13-water.md', 'Why the flats stay wet and how runoff chooses an outlet'],
  ['docs/superpowers/evidence/2026-12-13-water/island.csv', 'Matched 15-day island histories'],
  ['docs/superpowers/evidence/2026-12-13-water/coast.csv', 'Nine small coastal experiments'],
  ['docs/superpowers/evidence/2026-12-13-water/testdata/coast_test.go', 'Reproduce the coastal experiments'],
  ['docs/superpowers/evidence/2026-12-13-water/testdata/controls_test.go', 'Reproduce the shelf, lake, groundwater and root controls'],
  ['docs/reviews/2026-12-13-glade.md', 'Ten years of drainage on the original island and the raised terrace'],
  ['docs/superpowers/evidence/2026-12-13-glade/daily.csv', 'Daily island flooding, flood deaths and living populations'],
  ['docs/superpowers/evidence/2026-12-13-glade/checkpoints.csv', 'Island state hashes, event digests and water totals every 15 days'],
  ['docs/superpowers/evidence/2026-12-13-glade/testdata/horizon_test.go', 'Reproduce the paired island measurements with a Go test overlay'],
  ['docs/reviews/2026-12-13-transport.md', 'Transport, drainage, implementation fixes and release decision'],
  ['docs/superpowers/evidence/2026-12-13-transport/annual.csv', 'Annual stocks, tree counts and transfers in each landscape'],
  ['docs/superpowers/evidence/2026-12-13-transport/runs.csv', 'Transport experiments, water budgets and reproduction hashes'],
  ['docs/superpowers/evidence/2026-12-13-transport/beds.csv', 'Flood exposure by support elevation in the original rectangle'],
  ['docs/superpowers/evidence/2026-12-13-transport/sites.csv', 'All eligible basin clearings and the reach of their opening stands'],
  ['docs/superpowers/evidence/2026-12-13-transport/parents.csv', 'Flood deaths and seed destinations of reference stand parents'],
  ['docs/superpowers/evidence/2026-12-13-transport/establishment.csv', 'Established offspring, generation overlap and biomass shares'],
  ['docs/superpowers/evidence/2026-12-13-transport/long.csv', 'Twenty-year seed, edge and spring observations'],
  ['docs/superpowers/evidence/2026-12-13-transport/flights.csv', 'Observed and expected destinations of upland seeds'],
  ['docs/superpowers/evidence/2026-12-13-transport/layouts.py', 'Reproduce the four diagnostic landscapes with Go build overlays'],
  ['docs/reviews/2026-12-13-nutrients.md', 'W4.1 nutrient model, ecological findings and next decision'],
  ['docs/superpowers/evidence/2026-12-13-w41/checks.csv', 'W4.1 controls, scale, three-year basins and short island pilot'],
  ['docs/superpowers/evidence/2026-12-13-w41/bench.csv', 'W4 and W4.1 island checkpoint and restore measurements'],
  ['docs/superpowers/evidence/2026-12-13-w41/beds.csv', 'W4.1 soil supports and flood exposure by elevation'],
  ['docs/superpowers/evidence/2026-12-13-w41/gaps.csv', 'W4.1 gap recovery at three and twenty years'],
  ['docs/superpowers/evidence/2026-12-13-w41/annual.csv', 'W4.1 annual plant, seed and nutrient counts'],
  ['docs/superpowers/evidence/2026-12-13-w41/fates.csv', 'W4.1 species losses and returns from seed'],
  ['docs/superpowers/evidence/2026-12-13-w41/roots.csv', 'W4.1 tree reserves before nutrient deaths'],
  ['docs/superpowers/evidence/2026-12-13-w41/runs.csv', 'W4.1 long runs, hashes and conservation checks'],
  ['docs/reviews/2026-12-13-ecosystem.md', 'Original W4 study of basin and grove failures'],
  ['docs/superpowers/evidence/2026-12-13-resilience/annual.csv', 'Annual plant, seed and nutrient counts'],
  ['docs/superpowers/evidence/2026-12-13-resilience/fates.csv', 'Species losses, germinations and returns from seed'],
  ['docs/superpowers/evidence/2026-12-13-resilience/roots.csv', 'Root zones and reserves before 205 tree deaths'],
  ['docs/superpowers/evidence/2026-12-13-resilience/runs.csv', 'Seven long runs, hashes and conservation checks'],
]
const sources = [
  'docs/running.md',
  ...resilience.map(([file]) => file),
  'docs/adr/0021-post-w6-corrections.md',
  'internal/world/workshop.go', 'internal/world/workshop_observe.go', 'internal/world/craft_offer.go',
  'internal/world/work_light.go', 'internal/world/garden.go', 'internal/world/water_action.go',
  'cmd/worldlab/workshop.go', 'cmd/worldlab/home.go', 'internal/world/ladder.go', 'internal/world/pick_up.go', 'internal/world/works.go', 'internal/world/letters.go', 'internal/world/edit.go',
  'internal/world/animals.go', 'internal/world/tame.go', 'internal/world/finds.go', 'internal/world/containers.go', 'internal/world/upkeep.go', 'internal/world/restore_old.go', 'internal/world/trade.go', 'internal/world/animals_test.go', 'worlds/island/entities.json',
  'scripts/examples/workshop.json', 'docs/superpowers/plans/2026-12-08-block-world-roadmap.md',
  'docs/reviews/2026-12-13-repository-review.md', 'docs/reviews/2026-12-13-benchmarks.csv',
  'docs/superpowers/evidence/2026-12-13-w4-basins.csv', 'cmd/worldlab/vegetation_verify_gates.go',
  'scripts/verify-vegetation.sh', 'internal/store/worldlog.go', 'internal/store/filelog/filelog.go',
  'internal/mind/budget/ledger.go', 'apps/web/src/scene/stream/ws.ts', 'apps/web/src/observer.ts',
  'packages/contracts/src/stream.ts', 'internal/mind/decide.go', 'internal/mind/think.go',
  'internal/mind/models/models.go',
  'docs/adr/0015-vegetation.md', 'docs/superpowers/plans/2026-12-12-world-4-vegetation.md',
  'docs/superpowers/plans/2026-12-13-world-4-1-nutrients.md', 'docs/superpowers/plans/2026-12-13-nutrient-transport.md',
  'docs/superpowers/plans/2026-12-13-glade-drainage.md', 'docs/superpowers/specs/2026-12-08-block-world-design.md',
  'docs/superpowers/specs/2026-12-11-world-3-hydrology-design.md', 'docs/superpowers/specs/2026-12-12-world-4-vegetation-design.md',
  'docs/superpowers/specs/2026-12-13-world-4-1-nutrients.md',
  'docs/superpowers/plans/2026-12-12-world-4-calibration.md', 'cmd/worldlab/vegetation.go',
  'cmd/worldlab/vegetation_verify.go', 'internal/world/vegetation.go', 'internal/world/allocation.go',
  'worlds/fieldlab/manifest.json', 'cmd/worldlab/view.go', 'cmd/worldlab/hydrology.go',
  'internal/runtime/runtime.go', 'internal/world/rain.go', 'internal/world/weather.go', 'internal/world/soil.go', 'internal/world/waterbudget.go',
  'internal/world/snow.go', 'internal/world/ice.go', 'internal/world/dormancy.go', 'worlds/seasonlab/manifest.json',
  'cmd/worldlab/seasons.go', 'cmd/worldlab/seasons_criteria.go', 'cmd/worldlab/island_verify.go',
  'docs/adr/0014-complete-worlds.md', 'contracts/README.md',
  'docs/superpowers/plans/2026-12-11-world-3-soil-and-hydrology.md',
  'docs/superpowers/plans/2026-12-11-world-3-calibration.md',
  'docs/superpowers/plans/2026-12-12-world-3-1-foundation.md',
  worldFile, assetFile, replayFile, 'internal/world/observe.go', 'internal/world/actions.go',
  'cmd/runtime/main.go', 'internal/runtime/restore.go', 'internal/world/kernel.go', 'internal/mind/mind.go', 'internal/world/step.go', 'docs/architecture.md',
  'docs/superpowers/plans/2026-12-10-world-first.md', 'docs/superpowers/plans/2026-12-11-world-1-durable-kernel.md',
  'docs/superpowers/plans/2026-12-11-world-2-weather.md',
  'docs/brainstorming/Symbios Cognitive Architecture and Emergent Intelligence.md'
]

const name = s => s.replace(/^.*\./, '').replaceAll('_', ' ')
const stack = items => items.map(i => i.quantity + ' × ' + i.itemType).join(' + ')
const seconds = ms => (ms / 1000) + ' s'
const table = (cols, rows) => [cols, cols.map(() => '---'), ...rows]
  .map(row => '| ' + row.map(cell => String(cell).replaceAll('|', '\\|')).join(' | ') + ' |').join('\n')

function source(file, label = file) {
  if (!sources.includes(file)) throw new Error('Unknown wiki source ' + file)
  return '[' + label + '](/source/' + encodeURI(file) + '.txt)'
}

export function sourceLinks(files) {
  return '\n\nSources · ' + files.map(file => source(file)).join(' · ') + '\n'
}

function writeChanged(path, value) {
  const bytes = Buffer.isBuffer(value) ? value : Buffer.from(value)
  if (existsSync(path) && readFileSync(path).equals(bytes)) return
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, bytes)
}

export function refreshReference(root) {
  for (const [name, content] of Object.entries(buildReference(root))) {
    writeChanged(join(root, 'docs/wiki/.generated', name + '.md'), content + '\n')
  }
}

export function watchReference(root, server) {
  const trees = ['worlds/island/', 'assets/runtime/', 'internal/world/', 'internal/runtime/', 'internal/blocks/', 'generated/go/contracts/', 'docs/wiki/observe/']
  server.watcher.add([...sources, ...trees].map(path => join(root, path)))
  let timer
  server.watcher.on('all', (event, file) => {
    if (!['change','add','unlink'].includes(event) || file.endsWith('_test.go')) return
    const path = relative(root, file)
    if (!sources.includes(path) && !trees.some(tree => path.startsWith(tree))) return
    clearTimeout(timer)
    timer = setTimeout(() => {
      try { refreshReference(root) }
      catch (err) { server.config.logger.error('Wiki refresh failed: ' + err.message) }
    }, 350)
  })
  server.httpServer?.once('close', () => clearTimeout(timer))
}

function buildReference(root) {
  const read = file => readFileSync(join(root, file), 'utf8')
  const world = JSON.parse(read(worldFile))
  const assets = JSON.parse(read(assetFile)).assets
  const observation = execFileSync('mise', ['exec', '--', 'go', 'run', './docs/wiki/observe'], { cwd: root, encoding: 'utf8' })
  const obs = JSON.parse(observation)
  // The installed schedule and opening census for diagrams and the home page.
  const facts = execFileSync('mise', ['exec', '--', 'go', 'run', './docs/wiki/observe', '-facts'], { cwd: root, encoding: 'utf8' })
  writeChanged(join(root, 'docs/wiki/.generated/facts.json'), facts)
  const handlers = new Set(JSON.parse(facts).handlers)
  const implemented = world.actions.filter(a => handlers.has(a.kind))
  const pending = world.actions.filter(a => !handlers.has(a.kind))
  const available = obs.availableActions.map(a => a.kind)
  if (available.some(kind => !handlers.has(kind))) throw new Error('Observation offers an unhandled action')
  const publicDir = join(root, 'docs/wiki/public/source')
  const gallery = join(root, 'docs/wiki/public/gallery')
  writeChanged(join(gallery, 'manifest.json'), read(assetFile))
  for (const asset of assets.filter(a => a.runtime)) {
    const path = asset.runtime.path
    if (!/^assets\/runtime\/[\w./-]+\.glb$/.test(path) || path.includes('..')) throw new Error('Invalid model path ' + path)
    const target = join(gallery, path.slice('assets/runtime/'.length))
    writeChanged(target, readFileSync(join(root, path)))
  }
  for (const file of sources) {
    const out = join(publicDir, file + '.txt')
    writeChanged(out, read(file))
  }
  writeChanged(join(publicDir, 'observation.json'), observation)
  const materialLink = item => world.blocks.materials.some(m => 'block.' + m.slug === item)
    ? '[' + name(item) + '](/materials#' + item.slice(6).replaceAll('_', '-') + ')' : name(item)
  const itemRules = new Map(world.workshop.items.map(item => [item.itemType, item]))
  const stackLimit = item => Math.min(world.inventory.maxStack, item.stackLimit ?? world.inventory.maxStack)
  const quantities = (items, fuel) => items.map(i => i.quantity + ' × ' + materialLink(i.itemType) +
    (i.itemType === fuel ? ' (fuel)' : '')).join(' + ')
  const recipeEntry = (recipe, station) => {
    const { recipeId, inputs, outputs, fuelItemType, durationMillis, processMillis, minLightPermille, toolItemType } = recipe
    const cost = quantities(inputs, fuelItemType) + ' → ' + quantities(outputs)
    const details = ['Actor ' + seconds(durationMillis) + (processMillis ? ' to load' : '')]
    if (processMillis) {
      const period = processMillis % 3600000 === 0 ? processMillis / 3600000 + ' h' : seconds(processMillis)
      details.push('Unattended ' + period, 'Pickup 1 s')
    }
    if (fuelItemType) {
      const fuel = itemRules.get(fuelItemType)
      const count = inputs.find(i => i.itemType === fuelItemType).quantity
      details.push((count * fuel.fuel) + ' fuel points', 'Heat ' + recipe.heatRequired + ' of ' + station.heatLimit)
    }
    if (recipe.restrictedAir) details.push('Restricted air')
    if (toolItemType) details.push('Requires ' + name(toolItemType) + ' (retained)')
    if (minLightPermille) details.push('Work light ≥ ' + minLightPermille + '‰')
    for (const { itemType } of outputs) {
      const item = itemRules.get(itemType)
      if (item.stackLimit) details.push(name(itemType) + ' stacks to ' + stackLimit(item))
      if (item.slotBonus) details.push('+' + item.slotBonus + ' slots once')
    }
    return '### ' + name(recipeId) + '\n\n**' + cost + '**\n\n' + details.join(' · ') + ' · `' + recipeId + '`'
  }
  const recipeGroups = [undefined, ...world.workshop.stations].map(station => {
    const group = world.recipes.filter(r => r.stationAssetId === station?.assetId)
    const title = station ? 'At the ' + name(station.itemType) : 'By hand'
    return ['## ' + title + ' (' + group.length + ')', ...group.map(r => recipeEntry(r, station))].join('\n\n')
  })
  const recipesFor = item => world.recipes.filter(r => r.inputs.some(i => i.itemType === item))
    .map(r => '[' + name(r.recipeId) + '](/recipes#' + r.recipeId.slice(7).replaceAll('_','-') + ')').join(', ')
  const v = world.blocks.volume
  const { climate, soil } = world
  const percent = permille => (permille / 10) + '%'
  const conditions = [...new Set(obs.blocks.nearby.map(b => b.groundCondition).filter(Boolean))]
  const xyz = p => [p.x, p.y, p.z].join(' × ')
  const targetNames = { entity_scenery_or_source: 'entity, scenery or source', entity_item_or_source: 'entity, item or source' }
  const actionsTable = list => table(['Action','Purpose','Target','Configured range','Time limit'],
    list.map(a => [a.kind, a.description, targetNames[a.target] ?? a.target.replaceAll('_',' '), a.rangeMeters ? a.rangeMeters + ' m' : '—', seconds(a.maxDurationMillis)]))

  const yields = (species, mode) => species.yields
    .filter(y => y.mode === mode || (mode === 'clear' && y.clearReserve))
    .map(y => '`' + y.itemType + '` (' + y.stages.join(', ') + ')').join('<br>') || '—'

  return {
    summary: '**' + assets.length + ' models** · **' + world.blocks.materials.length + ' block materials** · **' +
      world.recipes.length + ' recipes** · **' + implemented.length + ' actions implemented**',
    actions: [
      '## Implemented by Go (' + implemented.length + ')', actionsTable(implemented),
      ...(pending.length ? ['## Awaiting handlers (' + pending.length + ')', actionsTable(pending)] : []),
      '## Available at spawn (' + available.length + ')',
      available.map(kind => '`' + kind + '`').join(', '),
      '## Initial perception', 'At tick ' + obs.tick + ', ' + obs.creatureId + ' can see ' + obs.visibleEntities.length +
      ' entities and ' + obs.scenery.length + ' scenery props in the ' + obs.environment.region + ' region. ' +
      (conditions.length ? 'Visible ground conditions include ' + conditions.map(name).join(', ') + '. ' : '') +
      'Go checks reach, inventory, and targets again when a command arrives. [Read the complete initial observation](/source/observation.json).'
    ].join('\n\n'),
    soils: table(['Surface', 'Capacity (mm)', 'Initial fill', 'Infiltration (mm/h)', 'Drainage (mm/h)', 'Nutrients'],
      soil.profiles.filter(p => p.capacityMm > 0).map(p => [
        materialLink('block.' + p.material), p.capacityMm, percent(p.initialFillPermille),
        p.infiltrationMmPerHour, p.drainageMmPerHour, p.nutrients
      ])),
    materials: world.blocks.materials.map(m => {
      const details = [m.category, m.diggable ? 'dig in ' + seconds(m.digMillis) + ' → ' + m.yields : 'cannot be dug',
        m.placeable ? 'placeable' : 'cannot be placed']
      if (m.liquid) details.push(m.liquid.wets ? 'wets adjacent wettable blocks' : 'does not wet adjacent blocks')
      else if (m.category !== 'air') details.push(m.wettable ? 'can become wet' : 'no wet contact flag')
      const recipes = recipesFor(m.yields)
      if (recipes) details.push('Used in ' + recipes)
      const item = itemRules.get('block.' + m.slug)
      if (item) details.push('Hardness ' + item.hardness)
      if (item?.fuel) details.push(item.fuel + ' fuel points per block at heat ' + item.heat)
      if (m.liquid) details.push('flow every ' + m.liquid.stepTicks + ' ticks, spill head ' + m.liquid.spillHeadMm + ' mm, minimum depth ' + m.liquid.minDepthMm + ' mm, ' + m.liquid.lipLitersPerTick + ' L per lip per tick')
      return '## ' + name(m.slug) + '\n\n' + details.join(' · ') + '.'
    }).join('\n\n'),
    recipes: [
      '## Full recipe reference',
      'The installed island has **' + world.recipes.length + ' recipes**. The opening pack and surroundings allow **' +
        obs.workshop.recipes.length + '** of them at spawn. Each entry gives the cost of one batch. Fuel is already counted in the inputs.',
      'The pack starts with ' + world.inventory.slots + ' slots. A stack holds up to ' + world.inventory.maxStack +
        ' units unless the item sets a lower limit. A bag takes a slot of its own.',
      ...recipeGroups
    ].join('\n\n'),
    scenery: [
      table(['Plant profile', 'Gather at these stages', 'Clear at these stages'], world.vegetation.species.map(s =>
        [name(s.slug), yields(s, 'gather'), yields(s, 'clear')])),
      '### Other scenery',
      table(['Scenery', 'Gather yield per use', 'Uses', 'Clear yield'], world.scenery
        .filter(s => !s.species && (s.clear || s.gather))
        .map(s => [name(s.kind), s.gather ? stack(s.gather.yields) : '—', s.gather?.uses ?? '—', s.clear ? stack(s.clear.yields) : '—']))
    ].join('\n\n'),
    world: table(['Parameter','Installed value'], [
      ['Island', world.name + ' · ' + world.worldId], ['Seed', world.seed], ['Protocol',world.protocolVersion],
      ['Asset manifest',world.assetManifestVersion], ['Fixed step',world.clock.stepMillis + ' ms'],
      ['Biological step setting',world.clock.bioStepMillis + ' ms'], ['Day length', world.clock.dayLengthMillis / 3600000 + ' hours'],
      ['Starting fraction of day',world.clock.startTimeOfDay],
      ['Year length', climate.yearLengthDays + ' world days'], ['Latitude',climate.latitudeDegrees + '°'],
      ['Axial tilt',climate.axialTiltDegrees + '°'], ['Weather regions',name(climate.regionLayout)],
      ['Shallow groundwater capacity',soil.groundwaterCapacityMm + ' mm'],
      ['Groundwater at startup',percent(soil.groundwaterInitialFillPermille)],
      ['Block volume (X × Y × Z)',xyz(v.size)],
      ['Origin in metres (X × Y × Z)',xyz(v.origin)], ['Block edge',v.blockMeters + ' m'], ['Chunk edge',v.chunkSize + ' blocks'],
      ['Asset voxel edge',world.blocks.voxelMeters + ' m'], ['Build bounds (inclusive)',xyz(world.placement.min) + ' to ' + xyz(world.placement.max)],
      ['Vision range',world.perception.visionRangeMeters + ' m'], ['Visible entity limit',world.perception.maxVisibleEntities],
      ['Known place limit',world.perception.maxKnownPlaces], ['Recent event limit',world.perception.maxRecentEvents],
      ['Inventory',world.inventory.slots + ' base slots, up to ' + world.inventory.maxStack + ' per stack'],
      ['Declared environment variables',world.environmentVariables.join(', ')]
    ]),
    indexModels: table(['Model','Category','Triangles','Clips'],assets.map(a => [
      '<a href="./models.html?asset=' + encodeURIComponent(a.assetId) + '#model-viewer" target="_self">' + a.assetId + '</a>',a.category,a.runtime?.triangles ?? '—',a.animationClips.map(c=>c.name).join(', ') || '—'])),
    references: [
      ...resilience.map(([file, label]) => source(file, label)),
      source('docs/reviews/2026-12-13-repository-review.md', 'Post-W4 repository review, priorities and verification commands'),
      source('docs/reviews/2026-12-13-benchmarks.csv', '97 benchmark samples including checkpoint and replay measurements'),
      source('docs/superpowers/evidence/2026-12-13-w4-basins.csv', '25 basin comparisons across five starting stands'),
      source('docs/superpowers/plans/2026-12-13-nutrient-transport.md','Nutrient transport and drainage plan'),
      source('docs/superpowers/plans/2026-12-13-glade-drainage.md','Glade drainage plan'),
      source('docs/superpowers/plans/2026-12-13-world-4-1-nutrients.md','W4.1 nutrient reserves plan'),
      source('docs/superpowers/specs/2026-12-13-world-4-1-nutrients.md','W4.1 nutrient design and acceptance decision'),
      source('docs/superpowers/specs/2026-12-12-world-4-vegetation-design.md','W4 vegetation design'),
      source('docs/superpowers/specs/2026-12-11-world-3-hydrology-design.md','W3 soil and hydrology design'),
      source('docs/superpowers/specs/2026-12-08-block-world-design.md','Block world design'),
      source('docs/superpowers/plans/2026-12-12-world-4-calibration.md','W4 pilots, frozen criteria and validation evidence'),
      source('docs/superpowers/plans/2026-12-12-world-4-vegetation.md','W4 implementation and release checks'),
      source('docs/adr/0015-vegetation.md','Plant ownership, schedule and public batches'),
      source('docs/superpowers/plans/2026-12-12-world-3-1-foundation.md','W3.1 release checks and final review'),
      source('docs/adr/0014-complete-worlds.md','Why all worlds require climate and soil'),
      source('docs/superpowers/plans/2026-12-11-world-3-calibration.md','Soil profiles, paired experiments and two-year results'),
      source('docs/superpowers/plans/2026-12-11-world-3-soil-and-hydrology.md','W3 soil and hydrology implementation record'),
      source('contracts/README.md','Protocol, World Lab messages and recovery rules'),
      source('docs/architecture.md','Genesis architecture and acceptance criteria'),
      source('docs/superpowers/plans/2026-12-10-world-first.md','World-first plan'),
      source('docs/superpowers/plans/2026-12-11-world-1-durable-kernel.md','Durable world execution plan'),
      source('docs/superpowers/plans/2026-12-11-world-2-weather.md','Weather experiment and two-year gate'),
      source('docs/brainstorming/Symbios Cognitive Architecture and Emergent Intelligence.md','Cognitive design and experiments')]
      .map(link => '- ' + link).join('\n')
  }
}
