# Voxel island renderer and World Lab viewer

The observer renders a handcrafted voxel island, the creature and its home. Go owns the simulation. `StreamTracker` checks snapshots, deltas and events ([ADR 0005](../../../../docs/adr/0005-durable-events-vs-transient-deltas.md)). `BlockSync` verifies terrain, water, scenery and public plants against the stream ([ADR 0015](../../../../docs/adr/0015-vegetation.md)). The renderer interpolates poses and adds cosmetic motion.

```
StreamTransport ──► StreamDriver ──► WorldStore ──────────► EntityRegistry ──► three.js scene
(live, replay,       (StreamTracker:    (entities, env,         (variants, floating
 World Lab)           apply / resync /    recent events)          parts, lights, held items)
                      backfill / stale)
                         ├──────────► BlockSync ──► BlockStore ──► ground, water, props, vegetation
                         └──────────► PoseInterpolator ──► CreatureController (clips, gaze, blink, droop)
```

## Run it

```sh
pnpm install --frozen-lockfile
pnpm --filter @symbios/web assets      # compile assets/source → assets/runtime (deterministic)
pnpm --filter @symbios/web dev         # http://127.0.0.1:5173/ (live; start the runtime: go run ./cmd/runtime)
```

Without `stream`, the page observes `wld_island` over the same-origin WebSocket `/v1/worlds/wld_island/stream`. The dev and preview servers proxy `/v1` to `http://127.0.0.1:8080`. Set `SYMBIOS_RUNTIME_URL` to override it. Keep `changeOrigin` off for the runtime's origin check. A replay works offline using the committed `world/island.blocks.json.gz` as its block download.

### Live recovery

- Each socket requires one `hello` before data. An error can arrive first. Go currently sends a snapshot on every connection, then deltas, events and heartbeats. A revision gap requests a fresh snapshot. The observer ignores older snapshots within the same epoch and accepts a fresh baseline when the epoch changes.
- Missed durable events come from `/events`. The observer checks the world, sequence numbers and page cursor. One 30-second deadline covers the entire backfill, up to 50 pages of 100 events each. A `/blocks` download has its own 30-second deadline.
- Each new epoch needs a verified block baseline. A reconnect in the same epoch can reuse the mirror if the stream summary agrees. A mismatch or an incomplete plant batch can trigger another download. The last verified terrain stays visible during recovery.
- The viewer allows 15 seconds each for the handshake and a usable snapshot. After a hidden tab wakes, a queued snapshot gets one frame to restore the stream. Once live, silence beyond 2.5 heartbeat intervals marks the stream stale. Recoverable failures reconnect with backoff from 500 ms to 8 seconds. A fatal error stops retries.

### Viewer controls

| URL parameter | Values | Effect |
| - | - | - |
| `stream` | `lab` | Isolated Go experiment with the lab dev server |
| `stream` | absent (live), `day`, `island-walk`, `revision-gap`, `epoch-change`, `dig-a-hole`, `build-a-wall`, `breach-the-lake` | Live runtime, synthetic day, or a contract fixture from `@symbios/contracts/fixtures`. `dig-a-hole` and `build-a-wall` replay four recorded block edits near the `home` bookmark. `breach-the-lake` replays plan 5's lake breach from Go: the dig, the new fall and two level drops (watch it at `view=breach`, `rate=10`) |
| `seek` | seconds | Start the day stream mid-day (server snapshot at that time) |
| `view` | `island`, `home`, `creature`, `cottage`, `lake`, `spine`, `cove`, `birch`, `map`, `bank`, `pond`, `garden`, `meadow`, `hens`, `hive`, `glade`, `stones`, `falls`, `spring`, `quarry`, `tower`, `cave`, `headland`, `lighthouse`, `wreck`, `breach` | Camera bookmark (keys `1`–`9` are the first nine) |
| `rate` | number | Replay speed |
| `quality` | `high`, `balanced`, `low` | DPR cap and shadow map size |
| `dpr` | number | Fixed pixel ratio (benchmarks) |
| `hud=0`, `follow=1`, `cinematic=1` | | Hide the cards, follow the creature, slow drift |
| `sky` | `thunder`, `fog`, `rainbow`, `shooting_stars`, `northern_lights`, several with commas, or `none` | A made-up sky to look at, with the weather that goes with it, on the dev server only (`dev/pretend-sky.ts`). The hour is `seek`'s: `?stream=day&seek=75&sky=rainbow`, `seek=40&sky=fog`, `seek=300&sky=thunder`, `seek=470&sky=northern_lights,shooting_stars`. Press `U` to look up |
| `mind` | `demo`, or a state such as `newborn`, `long`, `machine` or `away` | A made-up mind to look at the interface with, on the dev server only (`dev/mind-demo.ts`) |
| `boat` | `landed` or `visit` | Over a recording on the dev server only. Try `?stream=day&seek=120&boat=landed` to see the board, the kite and the paper lantern up close. `boat=visit` repeats a landing, two deliveries and a departure every 24 seconds. |
| `beacon` | `ruin`, `base`, `tower`, `room`, `lit` or `build` | A made-up lighthouse at each of its stages over a recording, with four hens and an egg by the garden and two worn tools in the creature's pack, on the dev server only (`dev/pretend-beacon.ts`). With `build` a stage is done every seven seconds. `spot=<x>,<z>` moves the hens. Try `?stream=day&seek=470&beacon=lit` for the night, `seek=334&beacon=lit&view=lighthouse` for dusk and `seek=120&beacon=base&view=hens` |
| `dog` | `play`, `poses`, `finds`, `moods`, `fire`, `run`, `walk` or `door` | A made-up dog over a recording, on the dev server only (`dev/pretend-dog.ts`). `spot=<x>,<z>` says where, with a third number for the height under a roof, and `dogfrom=<seconds>` where in the scene to begin: `?stream=day&seek=200&dog=play&spot=88,60&view=creature` |

Keys: `1`–`9` bookmarks, `Q`/`E` rotate 45°, `F` follow, `U` look up at the sky and down again, `P` perspective/ortho, `Tab` cinematic, `H` cards, `M` its mind, `L` the letters, `R` its last words again, `Esc` close what was clicked, `G` fullscreen, `WASD` pan. The mouse is look-only: left-drag pans, right-drag or Alt-drag orbits, the wheel zooms, and a click inspects the visible surface or object.

On a touchscreen, drag with one finger to rotate the camera. Slide two fingers together to pan across the island. Spread them to zoom in or pinch them closer to zoom out. Tap to inspect. A wall, floor or patch of ground shows the material, what digging yields and relevant tools or recipes. Water shows the local depth and fishing conditions. The open sea beyond the island has no measured depth. A click on the creature opens its pack and leaves the camera in place. Press `R` to show its last words again.

The arrow beside the clock expands the weather and needs, including the exact percentages. **Mind** starts folded and remembers an explicit choice. Tools keeps frame times, stream events and other technical readings under **Diagnostics**.

The cottage lantern lights the room, and as the sun goes down its light falls through the windows and the open door onto the grass. The door swings open as the sprout comes through and closes behind it. Individual tree crowns fade when they cross the sightline, including the resource oak. Use `?stream=day&view=creature&seek=36` to follow the sprout out of the cottage, or `?stream=day&view=bank&seek=103` to watch its muzzle reach the pond and a single ripple spread from the contact. On the live island `?view=meadow` shows the sheep. Click an animal to read what it is doing, then press F to follow it.

Sometimes the sky is worth looking at. The world says when: thunder in heavy rain, fog on still damp mornings, a rainbow when the sun gets under the rain, falling stars and northern lights on some clear nights. The card with the hour names it. Turn the camera down as far as it goes and further, and it raises its eyes to the sky, or press `U` (or choose **Tools → Sky**) to look where it is. Thunder comes as late as its lightning is far. For somebody whose system asks for less motion, lightning is only a slow glow in the clouds.

While the creature that you follow, or that a close view looks at, is in a house, that house opens: its roof goes, and so do the walls between it and the camera, with their door and windows. The far walls and all furniture stay. Turn the camera, and the walls change places. A house in front of it opens as well, and in a cave or under a roof on posts a hole opens where the blocks hide the creature. Only the picture changes: the sun, the lamps and the rain still find the whole house. From farther away than some 24 m of view it closes, and **Tools → Look inside** turns it off for good. Zoom all the way in, until the camera is in the room, to see the room with its ceiling.

Click a sign, a picture, a flag or a carving to see it large, with its title and who made it. A carving turns, by itself or by hand. A book opens at its pages, and the buttons or the left and right arrows turn them. A bottle shows the letter in it, which nobody signed. `Esc` or a click beside it closes the view. While the creature plays its flute or its drum, a note floats up for each tone. A drum has no tones: each note of the tune is one beat, a high one nearer the rim, and one paw comes down for it.

The **speaker** in the bar turns all island sounds on or off, including the Songbook. On a first visit the island starts quiet. If you left sound on, the next click or key press wakes it. The speaker lights up when the browser allows playback. Hiding the tab suspends sound.

The wind follows the weather. Listen for surf at the cove, ripples at open ponds and springs, birds by day and crickets on warmer nights. An open room softens the sounds outside, and they recede while you replay a performance. These sounds are made in the browser and have no effect on the world.

A flag shows its picture on both sides, the right way round, and moves in the island's own wind, as the shells of a wind chime do. A chest lifts its lid while the creature is at it, and one sees that there is something in it. Click it to read what. When the creature has picked up something small, it looks at it for two seconds before it puts it away.

While the creature fishes, it sits at the water with its rod out. The float flies out in the first second or so and bobs on the real surface. Nobody knows before the end of a cast whether something bites, so the float is only pulled under when the world has told of a catch. Then the fish, reed or twig comes up on the line, and the next cast is thrown. Listen for the plop of the float and for firewood crackling nearby. A stove sounds softer than an open fire. A campfire flickers, smokes and lights what is around it while its batch runs, and a creature that rests within three metres turns to it. All of this follows the world's time, so it stands still with a paused lab.

While a boat is on the beach, click it or choose **Tools → Visit boat**. Its board tells the original order. Its card shows what is still missing and what it offers in exchange. On a first look or a seek the boat sits on the sand. In motion, it glides in and out over four seconds. Only the model moves. The server decides when the order can be filled.

The old lighthouse stands on the south-east headland (`?view=lighthouse`). When the creature brings something for it, a few blocks hop to its foot, and one hears them. When a stage is done, dust hides it for a moment, and it looks different after that. A click tells how much of it is rebuilt and what it still wants. Once it is finished its lamp burns every night: two soft beams turn over the sea and the island, once in twelve seconds of the world's time, so everybody sees them in the same place. They come with dusk and go with dawn, and rain dims them. No beam gets under a roof or into a cave, for on the ground the light goes where the moon's light goes. For somebody whose system asks for less motion the beams stand still.

Four hens live by the garden (`?view=hens`). They peck, strut, rest and run away with a flutter, and close by one hears a soft cluck now and then. The creature's card names its worn tools, and the island's card says when the one in its paw is nearly worn out.

A dog shows how it feels. While it is strange it holds its tail low and its ears back. Once it is used to the creature it lifts them, and a friend wags. What the creature throws to it flies from the paw to the place that the world names, and lies there until the dog has it. What it carries is between its teeth. Hearts rise from it when it was stroked or brought back a stick, and a ring of them when it grew closer. It barks and yips softly, at most once in four seconds. A door opens for it as for the creature. Its card says what it does and how it stands with the creature, and has its name once it was given one.

The creature sits down at the little computer in the cottage as it would on a stool. To the world it only rests there. The viewer pulls the stool out from under the desk, seats the creature before the screen, and lets it type in short bursts with a look at the screen in between. The glass is dark until then. While somebody sits there it glows, rows of text grow with the strokes, and its light falls on the desk and on the face before it. Those rows are only the look of a text. What the creature really typed, what the machine answered and its files are in the **Machine** tab of its mind, which is there once it has sat down at one. A program or a model wrote all of that, so the page only ever takes it as text, and shows control characters as signs. To watch it at work, press `3`, or `F` and zoom in.

On the live island, a click on the letter box or **Letters** opens the letters between the creature and its visitors. A badge counts what it wrote since you last looked. The box's flag is up while a visitor's letter waits to be read. A posted letter reaches the runtime through the same-origin `/v1` proxy, which must not rewrite `Origin`, `Host` or `Sec-Fetch-Site`. A runtime with an admin token takes no letters from this page.

Open the hourglass after more than half an hour away. **While you were away** tells in at most six lines what happened since. On a first visit it tells of the last day. A line that leads somewhere can be clicked. `Esc` closes the card, and the hourglass on the bar brings it back. The lines come from the world's events, the mind's panel, the letters and what stands on the island now (`dev/away.ts`). The browser keeps the last visit of each world in `localStorage` under `symbios.visit.<world>`. Of a very long absence only the last 20,000 events are read, and the card says so. To see it at once, set `at` and `tick` there back by some hours, and `seq` and `wall` to those of an event of that time.

Use the number keys or a `?view=` link for camera bookmarks. **Tools → Island** returns to the wide view. The data source and camera settings are in **Tools**. During replays the "drop connection" button simulates a socket drop. Pressing it again reconnects, skipping the messages the server sent during the outage.

## Watch World Lab in 3D

The [illustrated lab guide](../../../../docs/wiki/lab.md) compares both irrigation runs and lists probe coordinates for the pool, film and bridge trials. Use the same protocol 6.0.0 checkout for Go and the viewer. Reload any older tabs after upgrading.

Run these commands in separate terminals from the repository root.

```sh
mise exec -- go run ./cmd/worldlab view -case irrigation -arm treatment
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Each new tab opens a paused Go run at tick zero. The viewer checks the selected experiment's initial block export and asset catalogue, then frames its default sampling site. Up to four sessions can coexist. [Open World Lab](http://127.0.0.1:5174/?stream=lab&quality=balanced).

- `3` goes to the creature and follows it, and `F` stops and starts that. In a comparison, `1` and `2` switch runs.
- Click or tap a block face or plant to inspect its supporting bed. **Other layer** cycles the supports beneath a bridge or roof. The highlighted square marks the probe. The inspector shows regional weather, soil moisture, heat, nutrients, light, committed water depth, surface film, shallow groundwater and any plant rooted there. Zone water and capacity refer to the whole connected soil zone. Uptake shows the amount granted and requested at the last soil step.
- Moist soil darkens with its measured moisture. Contact follows the block wet bit. Crops lean and straighten with Go's condition. Rain and snow fall everywhere, for a world has one weather, and stand still while the lab is paused. A missing support displays its status and coordinates. The inspector withholds private readings while the scene catches up to a verified batch.
- **Step** advances one simulation tick. **Play** advances at the selected speed. **Pause** allows the current request to finish. Type an absolute tick and press **Go** for a comparison. Go advances at most 3,000 ticks per request. Going backward replays the run, using an authenticated checkpoint when available.
- To compare irrigation arms, inspect the channel plant at (19, 3, 7) at tick 72,000. Restart the Go command with `-arm control` for the other arm. **Tools → Reconnect** fetches the current start again. The viewer restores the requested tick and probe when the case, arm, bundle and any recorded run digest match. A changed run opens at its own default site and tick zero.
- The initial `/v1/lab/start` read and each chart page have a 30-second deadline, including the response body. If startup fails, use **Reconnect** on the error screen. A field request that stalls for more than 15 seconds stops playback until you reconnect.
- The isolated dev server proxies `/v1/lab/start`, recorded `/v1/lab/vegetation` pages and the matching `/v1/lab/fields` socket. For alternate ports, pair `worldlab view -port <port>` with `SYMBIOS_LAB_URL=http://127.0.0.1:<port>` on the Vite command. **Tools → Live island** opens the ordinary read-only observer. On the standard dev server or production build, even a lab URL selects that observer.

### Recorded growth and succession

[Export the lineage trial](../../../../docs/wiki/lab.md#follow-a-carrot-lineage) and pass its `seeded` directory to `worldlab view -results` with the matching case, arm and seed. Expand **Population history**, choose a region and species, then click a chart or move the slider to seek to a recorded sample. The charts show total biomass, plant count, species count and the selected species' share of biomass. They exclude seed and withered stages.

Inspect the same support before and after a plant dies. Compare incident and effective light and the water and nutrients requested and granted. A new owner on the same bed is a different plant. These charts and exact probe readings are private to World Lab.

The public mirror assembles contiguous vegetation events in owner order, even across backfill pages. The block revision advances at the final part. The viewer publishes the batch only after the stream summary agrees. The format 2 fingerprint covers props and public plant records as well as terrain and water. An adopted plant keeps the original prop's ID and pivot, and the renderer draws it once.

For desktop and mobile Chrome checks use the [five-arm procedure](../../../../docs/superpowers/plans/2026-12-12-world-4-calibration.md#reproducing-the-performance-comparison-and-look-inspection). The validation run substitutes `20261208` and `check-CASE` for the pilot seed and paths.

## Layout

| Path | Role |
| - | - |
| `stream/ws.ts` | Live WebSocket handshake, world checks, bounded frame queue and reconnects |
| `blocks/sync.ts`, `blocks/plant-batch.ts` | Verify block downloads and summaries, replay missed edits and assemble complete plant batches |
| `stream/driver.ts` | Wraps `StreamTracker`. Applies actions, requests resync and backfill, tracks connection phase (live, resyncing, stale, disconnected) |
| `stream/world-store.ts` | Projection of snapshots and deltas (upserts, then poses, then removals), plus a ring of recent events |
| `stream/interpolation.ts` | Sim-time playback 150 ms behind the newest sample. No extrapolation. Speed-capped catch-up (max(2.2 m/s, 2× server speed), snap beyond 10 m). Over a step the walk goes first and the height takes what the cap leaves. Holds while frozen. `way` gives the points a creature walks to next |
| `stream/lab.ts` | Browser pacing and verified block sync for a private lab run |
| `stream/field-session.ts` | Validated lab startup and atomic pairing of the private sample, ordered events and snapshot |
| `dev/vegetation-charts.ts` | Check recorded pages against the run digest and sample cursor, draw population history and seek to a sample |
| `render/vegetation.ts` | Instance plants by appearance using committed stage, condition and product stock |
| `render/field-overlay.ts` | Sample framing, one instanced soil tint and the selected support marker |
| `stream/replay.ts` | Schedules recorded messages on simulation time, answers resync and backfill, simulates drops and reconnects |
| `fixtures/day-stream.ts` | Synthetic compressed day (600 s) on the shared terrain: sleep, wake, water, gather, eat, drink, inspect, rest, plant, sleep. Every message validates |
| `voxel/` | Grid DSL, AO greedy mesher, deterministic quantized GLB writer, asset source types |
| `pipeline/` | `build-assets.ts`: `assets/source/**/*.asset.ts` → GLB + `AssetManifest` (validated), and the island block world converted from the offline heightfield authoring (`island-authoring.ts`, `island-blocks.ts`). `--only world` or `--only id,id` rebuilds a part |
| `render/island-scene.ts` | Renderer, lights (sun with full-strength shadows, hemisphere), fog, adaptive DPR, frame loop |
| `render/terrain-lod.ts` | 32 m terrain chunks retain contact shading up close. Distant chunks simplify wall bands and worked ground. The coarse mesh casts the shadows. A dark floor lies under the whole volume (`underground`), so a camera inside a wall sees no bright sky through the hollow ground |
| `render/entities.ts` | Entity → visual registry: placement (construction anchors are authoritative), growth and fill variants, floating parts on their water body's level, light hints, held items, the letter box's flag, scatter hidden under footprints |
| `render/works.ts`, `render/notes.ts`, `tune.ts` | Words, pictures and carvings on the objects that bear them, drawn again only when they change and disposed of with them; the notes that float from a flute or a drum; a tune laid out in time, with the paws that beat it, so that a late viewer joins at the right place |
| `render/wind.ts` | The cloth of a flag, painted on both sides, and the threads of a wind chime: a pure function of the world's time and its wind. The cloth bends in the shader (`clothMaterial` in `render/materials.ts`), and its shadow is the flat cloth's |
| `render/lid.ts` | The lid of a chest, and what shows in it |
| `cast.ts`, `render/tackle.ts` | A cast of the fishing line laid out in time from the activity and the `fished` event alone, with the end of the last cast drawn before the next throw; the line, float, rings and catch between the rod's `tip` and the water |
| `render/fire.ts` | A burning campfire or stove: the flicker of its flames and light, sparks and smoke, and behind a stove's door only a thin wisp over the pipe, a pure function of the world's time |
| `render/animal.ts`, `render/manner.ts` | The clip of an animal from its mode, its seen speed and what it just did; for one that can be won over the bearing on top of it: tail, ears, head and mouth by its trust. The clips hold a calm dog |
| `restoring.ts`, `render/rebuild.ts` | What was brought to an old thing in the last seconds of the world's time; the blocks that hop and the dust. `render/entities.ts` keeps the old model until the dust is thick and the new one is loaded |
| `render/beacon.ts` | The finished lighthouse's light: the glow of its lamp at the asset's attachment point `light` (without one, over the middle of its top), two strips for the beams in the air, and `beaconOn` for the ground and open water, skipping cells beneath roofs and bridges. The ground takes it as a part of the key light, before its shadows, so it needs no light and no shadow map of its own ([its cost](#the-lighthouses-light-24-december-2026)) |
| `deeds.ts`, `render/hearts.ts` | What animals did in the last seconds of the world's time, for picture and sound alike; the hearts |
| `render/thrown.ts` | What flies to an animal, lies there for it, gets less while it eats, and goes from its mouth into a paw. Food without a model is a small bite in its own colour |
| `typing.ts`, `render/desk.ts` | The strokes and the rows of a creature at its machine laid out in time, for its paws and the screen alike; the desk's stool, lit glass and text. The light of the glass is a second pass over the desk and whoever sits there, twelve small draw calls while somebody does, so it takes none of the six lamps and never comes through a wall |
| `render/clips.ts` | The clips that belong to a thing in the creature's paws: playing the flute, drumming, and typing |
| `render/creature.ts` | Clip from activity, visual speed and perch (never from cosmetics), crossfades, the ease onto a perch and back, `climb` timed by height, one stretch after a sleep, gaze, blink, sprout droop by energy, the rod raised to throw and to draw in, fallbacks for missing clips |
| `render/feet.ts` | How high a walking creature is drawn. The server changes its height at once at a block's edge. The body rises over the last quarter metre before a step up and comes down past the edge of a step down, by the distance it walks, so any replay speed looks the same. Stairs are one even slope. Ladders, perches and deep water bypass it |
| `render/door.ts` | The leaf of a door. It opens for a creature whose way leads through the doorway or that stands in it, and closes when the body is clear. It folds back against the wall on the side away from the creature, or on the other one where a block or object leaves more room. A seek or a woken tab puts it in place at once, and a paused lab holds it |
| `render/indoors.ts` | Which block cells hide a creature under a roof: the room around it, found from the blocks, the doors and the windows, the flat cut under its roof, the walls that the camera looks at from behind, and the houses or rocks in the way. No drawing. Every rule has a second value for the way back, so nothing flickers |
| `render/cutaway.ts` | Draws that. The cells dissolve within half a second in the shader of the few block regions that they lie in, by a small 3D texture. Each kept block next to an opened one gets a face there, a little darker than its outside. What stands in an open wall leaves the view on its own and keeps its shadow. Closed, all regions have their usual material and nothing is worked out |
| `render/perch.ts` | Where the creature's model is drawn off its own position: in the bed it sleeps in (the activity's target, or the bed beside it), on the stool, chair or bed edge it rests on, in the middle of a rug, on the stool before its machine, against a ladder's rungs. The entity stays on the server's position. The camera that follows it and the words over its head go by where it is drawn |
| `render/camera.ts` | Elevated perspective three-quarter view by default, an ortho map bookmark, follow, cinematic drift. Everything eases |
| `render/daylight.ts` | The light of a moment from the hour, `daylight` and `cloud_cover`: sun or moon, sky, fog, water. The clouds are divided out of `daylight`; their shadow takes them back |
| `render/clouds.ts` | Cloud shadows over the ground and water and blocky banks on the horizon, a pure function of the world's time and weather ([ADR 0026](../../../../docs/adr/0026-light-and-sky.md)) |
| `render/lamp-rig.ts`, `render/lamplight.ts` | Six fixed point lights for the burning lamps nearest the view. Two cast shadows, and a lamp under a roof is lit only with one of them |
| `render/materials.ts` | The one voxel material: vertex colours, flat shading, wind sway and emissive from `_fx`, moonlit night grade (never on lamplight). Window panes are its see-through variant |
| `render/shader-patch.ts` | Replaces one place in a three.js shader, or fails |
| `render/water.ts` | Flat water per 32 m region and body from verified water bodies at `levelMm / 1000`, in each liquid's look (`render/liquid-looks.ts`). A level that moves within its layer moves its meshes in place; a cell change rebuilds only its region. A sea horizon, sky dome |
| `render/falls.ts` | One emitter per verified outlet. Visible particles use the liquid look and source head, in one instanced mesh |
| `render/rain.ts` | Rain, its splashes and snow, live and in the lab, from the fresh `precipitation_rate`, `air_temperature` and `wind_speed`: one instanced mesh of little boxes for each, a pure function of the visual clock, the view, the wind and the ground |
| `render/phenomena.ts` | What the sky shows that the world names in `phenomena`: it eases each in and out, tells the shaders, and grades the light under a storm, in a flash and under the northern lights. Without any it changes, makes and draws nothing |
| `render/air.ts` | Ground mist and the light of a rainbow, worked out in the shader of every voxel, water and sky pixel on its way to the eye. `mistFloor` is the map of the low ground that mist lies on |
| `render/aurora.ts` | The northern lights, drawn once a frame into a 720 × 224 map of the northern sky, which the sky reads and the water mirrors |
| `render/sky-events.ts`, `render/sky-sparks.ts` | When lightning strikes, thunder is heard and stars fall, and where, from the world's time and a fixed hash; the bolts and the stars as strips that face the eye |
| `render/props.ts`, `render/scatter.ts` | Instanced terrain props per asset and LOD, culled per instance; seeded cosmetic scatter in lazy 16 m chunks |
| `render/metrics.ts` | Frame interval, CPU and GPU-timer percentiles, draw calls, triangles, renderer string |
| `dev/` | Harness and interface: the cards (`hud.ts`), the creature's mind (`mind-panel.ts`) and the words over its head (`voice.ts`), its machine (`desk-view.ts`), the letters (`letters.ts`), what one missed while away (`away.ts`, `away-card.ts`), a work seen large (`work-view.ts`), the sound of the flute, the drum, the float and a fire (`flute.ts`), of a dog (`dog-voice.ts`), of a hen and of building (`hen-voice.ts`) and of rain and thunder (`weather-sound.ts`), the island ambience (`ambience.ts`, `waterside.ts`) and the shared audio device (`sound-device.ts`), a made-up sky, dog and lighthouse (`pretend-sky.ts`, `pretend-dog.ts`, `pretend-beacon.ts`), pale by day and dark by night (`ui.css`); `preview.html` renders asset sources live for authoring |
| `tools/capture.ts` | Review capture: screenshots, frame metrics, in-browser stream checks, block edit timing |
| `tools/cold-load.ts` | Cold and warm load profile of the live and day pages, alone or two servers interleaved |
| `tools/check-live-blocks.ts` | Live block mirror check against its own runtime running the dig-and-build script: two viewers, epoch and fingerprint, live edits with no reload, cleared scenery, restart. `--script <file> --until-rest` runs another script to rest instead (plan 5's breach) and checks each viewer's falls rig against `/blocks` |
| `tools/preview-asset.ts` | Asset authoring loop: screenshots and stats of sources, no build |
| `tools/check-vegetation.ts` | Compare desktop and mobile Chrome views against a recorded World Lab arm |
| `index.ts` | Public surface for Wave 1E |

## Rules this code keeps

- **No simulation in the renderer.** A held pose plays idle, never a walk. Gaze, blink, droop, sway, a door's leaf and the slope over a step are cosmetic. A visual never completes an action. The renderer's only randomness is blink timing.
- **Construction anchors win.** Grid-placed entities are positioned from `construction.anchor`, `footprint` and `rotation`. When `transform` disagrees, the registry warns once. The cottage bed's block anchor (237, 30, 278), a 2 × 3 footprint at a half turn, places its centre at (−9, 7, 11.75) metres.
- **Determinism where it matters.** Assets, terrain and scatter are pure functions of their sources and seeds, and `assets:check` fails on drift.
- **Missing art is visible.** The asset library supplies a translucent magenta box for missing models. The vegetation layer rejects a missing plant template because it needs the authored stage geometry.

## Look

The look pass (December 2026, `assets/captures/look-pass/`) calmed the ground and brought light and shade to the voxel-look study's numbers.

- **Ground.** Every surface has two tones (block colours in `blocks/`). Each 0.5 m block takes one of them from broad soft patches about 12 m across (`PATCH_BLOCKS = 24` blocks), with no per-block noise. Paths are one tone with a darker outer edge, tilled rows alternate soil and wet soil, and the walls under grass, dirt and paths run in level 0.5 m courses: earth down to 1.5 m, stone below that. Ground that touches water (a verified wet bit) is drawn at 0.75 of its colour (`WET_SHADE`, `blocks/mesher.ts`), with the same tones.
- **Light.** The light model is the study viewer's: a sun with full-strength shadows, plus a hemisphere and an ambient sky light and no fill light. The noon values (`render/daylight.ts`) are sun `#ffe8c4` at 2.35, hemisphere `#bfd8f2` / `#6b5a3f` at 0.55 and ambient `#9fc4ea` at 0.33. Water takes the same ambient, warmed by the horizon at dusk, and the falls' cubes take the water surface's light.
- **Rain and snow.** Every drop is a thin box and every flake a small cube, whose darker sides show it before snow. They fill a box around the camera's target that is made for a view of 2, 4, 8 … 512 m, and a view between two of them mixes both. So a drop is about two pixels wide on the creature and over the whole island, and nothing slides when the camera zooms. A drizzle has few and short drops, a downpour some nine times as many. The wind slants them, always from the west-south-west like the clouds. Each lands on the highest block of its column or on the water there, and what stands upwind catches it, so rooms and eaves stay dry. Up to views of about 50 m a drop splashes. It snows at or below 0 °C. One weather gives way to the next in about two seconds, and hard rain or snow draws the haze a little closer (`RAIN_HAZE` in `render/island-scene.ts`). In the hardest rain the placing takes 0.3 ms a frame close by and 0.9 ms over the whole island (measured on a busy M2 Pro), in one draw call.
- **The sky's rare moments.** Mist follows the lowest ground within ten metres, lies deeper in hollows and over water, and takes the light of the hour, gold toward a low sun. It is thinner before a close camera, so that the creature stays clear. A rainbow stands 42° around the point opposite the sun, red outside, and a fainter one at 51° the other way round. The drawn red is at 42.1°, measured from pixels in three views. It shows by how much rain lies in front of a thing, so hills cover it and a view from above has it faintly over the sea. The map view has mist and no bow, bolts or stars. Lightning is one soft swell of a second and a half, never twice within six seconds (four of watching, however fast a recording plays). In the worst case, a bolt in the middle of a raised view at night, the mean relative luminance of the picture rises by 0.11 for a moment. At 2560 × 1600 on a busy M2 Pro mist takes 0.5 to 1.5 ms of a frame on the GPU, a rainbow and the northern lights up to 0.8 ms each, and lightning and stars less than can be measured. Without any of them the shaders ask a number and go on, which takes 0.2 to 0.3 ms.
- **Open houses.** The cut is flat and follows whole blocks: one layer under the roof, the outline of the walls on the floor, and the posts at the ends of the far walls. A cut face has 0.85 of its block's side colour and 0.45 of the sun (`render/cutaway.ts`), and no shadow falls on it, for that would be the house's own. A room is as dark by day as its windows leave it. Rain and snow are left out in front of an open room. Measured on an M2 Pro at 3200 × 1800, with open and closed by turns in one page: 0.8 ms more GPU time a frame while a house is open and 0.1 ms more CPU time. Opening takes 4 ms once, 7 ms the first time, and no frame of a 120 Hz screen was dropped. Closed, a frame draws the same meshes with the same shaders in the same order as before.
- **Contrast targets.** At noon, a shadowed top face reads 0.25–0.31 of a sunlit one and a side turned from the sun 0.18–0.23 (`shadeRatios`, linear luminance; measured 0.282 and 0.202). `render/daylight.test.ts` pins both.
- **Sun shadow box.** One 4096 map covers everything the camera sees (`render/sun-shadow.ts`). It is fitted to the view frustum, the island and the visible height range, and snapped to whole texels and quarter-octave sizes. It is refitted only when the map refreshes. In close-ups the box is at most 72 m across (36 m half-size), twice the old fixed box. Long views spread the same map over up to 400 m, so their shadows are softer. The pictures of plan 7 showed no ragged or missing shadow, so there are no cascades.

## Verification

| Command | What it checks |
| - | - |
| `pnpm --filter @symbios/web exec vitest run src/scene` | Fixture cursors and decisions, no teleport (per-frame step ≤ catch-up cap), revision-gap and epoch-change hold then blend, drop and resume, day stream validity, poses on terrain, reconnect with skipped messages in ≤ 1 resync, mesher and GLB round trip, terrain pins |
| `pnpm --filter @symbios/web assets:check` | Compare GLBs, manifest and uncompressed block JSON byte for byte. Detect orphaned `.glb` and `.blocks.json.gz` exports |
| `pnpm --filter @symbios/web capture` (dev server running) | Screenshots to `assets/captures/0b-review/`, frame metrics, the same stream checks in a real browser loop (every pose step within the interpolator's cap at the scene's frame dt), and every requested URL checked (no `terrain/`, no `/v1` in a replay, no recorded export when live). The checks also replay `build-a-wall` at `view=home` and count, for each recorded edit, the animation frames from the one that received its `edit` publication to the one whose render first draws it (no chunk left to mesh and the drawn ground is the publication's store; 1 is the publication frame's own render). Any edit over `EDIT_FRAMES` (2), drawn before the scene was ready, or with fewer than its four regions replaced fails the capture. `--edit` runs only that, and writes its report to the untracked `apps/web/.captures/edit` unless `--out` is given. `--live` also checks the live page (runtime running) and that a stalled socket turns it stale within 2.5 heartbeats. `--window-position x,y` pins the window to one display, and so its refresh rate, when runs are compared |
| `pnpm --filter @symbios/web run cold-load --base <dev server> [--max-task 50]` | Cold-load phases, ready time, longest main-thread task, peak and retained heap, transfer, and a warm reload, of the live and day pages, each run in a fresh context with the HTTP cache off; fails over `--max-task`. `--compare before=<url>,after=<url>` interleaves two servers' runs and compares their median ready times |
| `pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts` | Builds and starts its own runtime on a free loopback port (running `scripts/examples/dig-and-build.json` at time scale 4) and a dev server proxied to it, opens the live page in two browser contexts, and compares each viewer's epoch and block fingerprint (recomputed in the page from every cell it holds) with the runtime's snapshot. Each viewer's baseline must precede the script's first `blocks_changed`; after the script and one heartbeat each must match the snapshot again, hide exactly the scenery `/blocks` lists as cleared, and have published no reload after its baseline. Restarts the runtime and requires both viewers to leave `live`, download the new epoch and match its snapshot. Fails on any console error except refused reconnects while the runtime is down. Stops everything it started |
| `pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts --script scripts/examples/breach.json --until-rest` | Runs the breach script at time scale 4 until no flow event has arrived for 5 s (at most 600 s), then checks both viewers' epoch, fingerprint, block revision and falls emitters against the runtime, with no reload. Saves `breach-drained.png` and `breach-rest.png` (viewer A at `view=breach`) and its report to the untracked `apps/web/.captures/breach-live` |
| `pnpm --dir apps/web run capture -- --breach` (dev server running) | Replays `breach-the-lake` at `view=breach`, rate 10: frames to draw each block publication (budget 2), water and falls changes, the lake before and after, and `breach-before.png` and `breach-after.png` in the untracked `apps/web/.captures/breach` |
| `pnpm --filter @symbios/web fixtures:check` | The day stream validates, names the export's block fingerprint, and stands every pose on block support. The contract fixtures (`island-walk`, `revision-gap`, `epoch-change`, `dig-a-hole`, `build-a-wall`, `island-midmorning`) get the same checks in `fixtures/contract-fixtures.test.ts`; the edit streams' heartbeats must also name the export with their edits applied |
| `node src/scene/tools/edit-streams.ts [--write]` | `dig-a-hole.jsonl` and `build-a-wall.jsonl` and their `expectations.json` entries equal the generator's output; `--write` rewrites them (then run `make gen`) |
| `node src/scene/tools/terrain-map.ts [--step 4]` | ASCII map of the block export's exterior tops, materials and water |
| `pnpm --filter @symbios/web exec node src/scene/tools/soak.ts http://127.0.0.1:5173/` | A 30-minute Chrome run at 1920 × 1080 on high quality. Prints a JSON record each minute with frame times, heap, GPU object counts, warnings and stream progress. |

The stability run keeps one page and one stream driver open. It plays the ten-minute fixture at one-third speed and cycles through the island, creature, cottage, spine and map views once every five minutes. It samples retained JavaScript heap after a diagnostic garbage collection at startup and every ten minutes. The frame interval and CPU percentiles cover the most recent 1,800 frames. Frame and stall counts cover the full run.

### M2 Pro desktop check, 7 December 2026

Chrome 158 on the Apple M2 Pro rendered 218,493 frames in 30 minutes at 1920 × 1080 on high quality. The 95th-percentile frame interval in the 30 one-minute samples ranged from 9.1 to 10.3 ms. Eleven intervals exceeded 50 ms. The observer stayed live, reached event 44, and reported zero browser errors, scene warnings or WebGL context losses. [Minute-by-minute measurements](../../../../assets/captures/0b-review/stability-m2-pro.jsonl)

Retained JavaScript heap was 13.51, 13.93 and 13.86 MiB at minutes 10, 20 and 30 in the map view. The renderer held four textures throughout. Uploaded geometries rose from 143 to 303 as the cameras visited the island and remained at 303 from minute 22 through the end.

Desktop Safari 27.0.1 rendered the production build with WebGL2 on the same Mac. At `view=creature&seek=20&rate=0`, a pick at the sprout's face returned `ent_000001` through the open cottage roof. Safari reported zero page errors or asset warnings.

## Island block export

`assets/runtime/world/island.blocks.json.gz` is the format 2 opening `BlockWorld`. It contains 512 × 80 × 512 blocks of 0.5 m in 16³ chunks, water bodies, props and 1,268 public plants. [Go loads this export](../../../../internal/runtime/worlddata.go) with the island manifest, entities and asset catalogue. Live viewers request the runtime's current `/blocks` state.

Run `pnpm --filter @symbios/web assets -- --only world` to rebuild the opening from the terrain, rules and named entities. Go's `TestIslandExportAgrees` and the TypeScript test `island-blocks.bench.test.ts` decode the export, check fingerprints and time the work.

### Historical export measurement before W4

Measured on 8 December 2026 on the dev Mac, M2, best of three runs, after the water body anchors changed the fingerprint: 110,909 B gzipped (1,036,291 B of JSON), 2,258 chunks present and 2,862 omitted as air. TypeScript decodes every chunk in 11.3 ms, Ajv validation takes 1.7 ms, `verifyFingerprints` 132.6 ms and `validateWorld` 43.2 ms (ungated). Go's strict decode plus validation takes 44.1 ms and its `VerifyFingerprints` 22.1 ms. Both languages recompute the world fingerprint `70252d4ed62a11b0`. The gates are gzip ≤ 2 MB, TypeScript decode ≤ 150 ms, Go decode and validation ≤ 150 ms and Ajv ≤ 500 ms. `assets:check` compares the world file by its uncompressed JSON, because gzip bytes depend on the deflate implementation, and `island-blocks.test.ts` makes the same comparison so `make test` catches a stale export.

## Shadow refresh measurement

The current directional shadow map refreshes frequently around the animated sprout and less often at island scale. Camera moves, light changes, caster changes and resyncs can trigger an earlier update. The ordinary forest uses its opaque material until a canopy actually needs to fade.

Two alternating comparisons used the island bookmark at `seek=118&rate=0&quality=high&dpr=2` in Chrome on an Apple M2 Pro. Each run used a 1280 × 800 viewport, 100 warm-up frames, then 180 measured frames. Shadow passes count render calls with the shadow map enabled for refresh.

| Renderer | Shadow passes in 180 frames | Median GPU frame time, runs 1 / 2 | 95th percentile GPU time, runs 1 / 2 |
| - | - | - | - |
| Previous art viewer at `a0e2dfb` | 90 / 90 | 11.37 / 10.50 ms | 17.52 / 16.59 ms |
| Updated viewer | 6 / 7 | 9.97 / 8.05 ms | 16.20 / 14.47 ms |

## The lighthouse's light, 24 December 2026

Ardia on an Apple M2 Pro, 2626 × 1678 pixels at DPR 2 on high quality, at night (`?stream=day&seek=440&beacon=lit&hud=0`). The light was turned on and off in turns of six seconds. The numbers are the medians of five turns each for the whole island and three each for `view=lighthouse`.

| View | GPU p50, light on / off | CPU p50, on / off | Draw calls |
| - | - | - | - |
| island | 11.64 / 10.84 ms (each turn: 11.2–14.8 / 10.7–12.0) | 1.2 / 1.0 ms | +2 |
| lighthouse | 3.52 / 3.41 ms | 0.6 / 0.5 ms | +2 |

Other work ran on the Mac during the first turns, so a tenth of a millisecond means nothing here. The frame interval stayed at 8.3 ms. By day, and as long as the tower is not finished, a pixel compares one number and nothing more is drawn. What that comparison costs was not measured.

## First load and stream checks, 9 December 2026

Machine: Apple M1 Max (Chrome's renderer string), Chrome, 1600 × 900 at DPR 2 for the load. `pnpm --filter @symbios/web run cold-load --base <dev server> --runs 5 --max-task 50` opens each page in a fresh browser context and times it to the first frame drawn ready, with the `symbios:*` spans (`scene/timing.ts`), long tasks and long animation frames. Medians:

| Page | Ready | Longest task | Block store (verify and build) | Baseline publish | Props / scatter build |
| - | - | - | - | - | - |
| live, before | 1,323 ms | 470 ms | 333 ms in one task | 135 ms | 86 / 224 ms |
| live, after | 963 ms | none over 50 ms | 209 ms in 23 slices, ≤ 22 ms each | 29 ms | 84 / 251 ms, awaited in small steps |
| `?stream=day`, before | 1,331 ms | 483 ms | | | |
| `?stream=day`, after | 894 ms | none over 50 ms | 245 ms in 23 slices, ≤ 17 ms each | 28 ms | 86 / 252 ms |

The verification is unchanged: the same checks, order and messages (ADR 0012), with each chunk decoded once and hashed from that decode. The store yields between slices through a message channel, so frames draw while it runs. The baseline publish reads Ground's per-chunk-column caches and the verified water labels instead of sweeping the volume. Props and scatter shaders compile ahead of their first frame. The remaining frames over 50 ms (about 50–55 ms) pair a publish or terrain slice with a frame's render; schema compilation at startup takes about 40 ms per root schema.

**Stream checks**, in the real browser loop (creature tracked for 14 s, or 9 s around a dropped socket). Each step runs from the pose after one of the scene's `interp.update` calls to the pose after the next, so a pose written between calls counts, and is checked, at the frame dt the scene passed that call, against the interpolator's cap, max(2.2 m/s, 2 × the sample's speed) × dt (`stream/interpolation.ts`). A step over its cap fails the capture unless it is a documented snap (a jump beyond 10 m, or a frame with dt 0). A self-test moves the visual 0.5 m between two calls and fails the capture unless that is reported. At 120 Hz:

| Stream | Phases | Resyncs | Largest per-frame step (scene dt, cap) | Largest step / cap | Snaps |
| - | - | - | - | - | - |
| `revision-gap` | live → resyncing → live → stale | 1 | 0.0370 m in 16.8 ms (cap 0.0370 m: 2.2 m/s) | 1.00 | 0 |
| `epoch-change` | live → resyncing → live → stale | 1 | 0.0431 m in 25.0 ms (cap 0.0550 m: 2.2 m/s) | 1.00 | 0 |
| `island-walk` | live ⇄ stale (the fixture's 6 s gaps, see proposals C3) | 0 | 0.0834 m in 41.7 ms (cap 0.1001 m: 2.4 m/s = 2 × 1.2 m/s) | 1.00 | 0 |
| day stream, socket dropped and resumed with missed messages | disconnected → connecting → live | 0 | 0.0190 m in 8.3 ms (cap 0.0199 m: 2.4 m/s) | 0.95 | 0 |

The trailing `stale` in the fixture runs is expected: the fixtures end and stop sending. No run teleports. A step at its cap (ratio 1.00) is a catch-up after a resync or a coalesced delta; the largest step in metres follows the frame's dt, so a long frame (41.7 ms in `island-walk`) allows a longer step at the same speed. The earlier tracker timed its own animation-frame callbacks instead of the scene's dt, which is why its figures (0.038 m in 16.9 ms, and a "max speed" up to 2.9 m/s) could not be held against the cap.

With `--live`, the capture also stalls the live socket (open, no messages): the page leaves `live` 2.5 heartbeats after its last message (5,017 ms at a 2 s heartbeat) and the banner says "stale" 83 ms later, at the next 250 ms status refresh. With the runtime process paused (SIGSTOP) the page went stale 5,017 ms after its last message and returned to live after SIGCONT.

## Look pass performance capture, 8 December 2026

Same machine, viewport and quality as the original capture below. This time Chrome ran at 120 Hz, and every shot's frame interval was 8.3 ms at p50 and ≤ 10.3 ms at p99. Since that capture, the GPU cost of whole-island views has fallen by more than half, and so has their triangle count. Most of that came before the look pass: its own baseline, `look-pass/0-before`, already measured 5.0 ms and 1,868k triangles for `day-island`.

| Shot | GPU p50 / p95 ms | Draw calls | Triangles |
| - | - | - | - |
| day-island | 3.2 / 5.7 | 164 | 1685k |
| day-home | 2.1 / 4.8 | 93 | 797k |
| day-creature-closeup | 1.6 / 4.7 | 54 | 89k |
| day-cabin | 1.8 / 4.8 | 117 | 265k |
| dusk-pond | 1.9 / 4.9 | 48 | 85k |
| night-island | 4.2 / 8.8 | 167 | 1685k |
| map-ortho | 3.0 / 5.9 | 278 | 2695k |
| day-headland | 2.2 / 5.6 | 69 | 729k |
| late-headland | 2.2 / 5.1 | 69 | 729k |
| night-glade | 2.6 / 6.4 | 37 | 763k |

All nineteen shots are in `assets/captures/0b-review/report.json`. CPU time per frame is ≤ 1.9 ms at p95 in every shot. Draw calls and triangles include the shadow pass when the sampled frame refreshed it (`day-cabin`, `map-ortho` here).

## Original Wave 0B performance capture

From `pnpm --filter @symbios/web capture` on the development MacBook Pro (Apple M1 Max, Chrome, ANGLE Metal). Viewport 1600×900 at DPR 2 (3200×1800 drawing buffer), quality `high` (4096 shadow map), 256 × 256 island. These numbers are **not** from the target M2 host; re-run the capture there. The capture's Chrome ran at **60 Hz** for this run (earlier runs on the 64 × 64 island were at 120 Hz), so the frame interval is vsync-bound at 16.7 ms and hides any headroom below that.

| Shot | Interval p50 / p95 / p99 ms | CPU p50 / p95 ms | GPU p50 / p95 ms | Draw calls | Triangles |
| - | - | - | - | - | - |
| day-island | 16.7 / 18.1 / 18.6 | 0.9 / 2.3 | 10.3 / 20.2 | 158 | 5350k |
| day-island-hud | 16.7 / 18.1 / 18.6 | 0.8 / 2.3 | 9.8 / 12.7 | 158 | 5350k |
| day-creature-closeup | 16.7 / 18.0 / 18.5 | 0.9 / 2.3 | 4.4 / 7.9 | 52 | 365k |
| dawn-cabin-cutaway | 16.7 / 18.0 / 18.5 | 0.6 / 1.7 | 4.4 / 7.7 | 96 | 989k |
| day-cabin | 16.7 / 18.0 / 18.4 | 0.6 / 1.6 | 4.5 / 8.5 | 89 | 1008k |
| day-garden | 16.7 / 18.0 / 18.5 | 0.6 / 1.7 | 4.5 / 8.0 | 46 | 313k |
| dusk-pond | 16.7 / 18.2 / 18.5 | 0.6 / 1.8 | 4.6 / 8.2 | 91 | 598k |
| night-island | 16.7 / 18.1 / 18.6 | 0.9 / 2.6 | 10.3 / 19.7 | 308 | 8146k |
| night-cabin | 16.7 / 18.0 / 18.6 | 0.6 / 1.7 | 4.2 / 7.8 | 51 | 654k |
| map-ortho | 16.7 / 18.1 / 18.6 | 0.8 / 2.2 | 10.0 / 19.8 | 137 | 4787k |
| day-stones | 16.7 / 18.0 / 18.4 | 0.5 / 1.4 | 6.1 / 10.9 | 48 | 2879k |
| day-quarry | 16.7 / 18.0 / 18.6 | 0.5 / 1.3 | 5.1 / 9.3 | 54 | 2176k |
| day-tower | 16.7 / 18.0 / 18.4 | 0.5 / 1.5 | 5.4 / 10.7 | 58 | 2698k |
| day-falls | 16.7 / 18.1 / 18.5 | 0.5 / 1.5 | 5.2 / 9.7 | 81 | 4100k |
| day-headland | 16.7 / 18.2 / 18.6 | 0.6 / 1.6 | 6.6 / 12.0 | 103 | 5327k |
| day-wreck | 16.7 / 18.1 / 18.6 | 0.5 / 1.4 | 4.4 / 8.4 | 76 | 1110k |
| night-glade | 16.7 / 18.1 / 18.6 | 0.5 / 1.3 | 6.4 / 12.4 | 56 | 5138k |

Interval p99 is ≤ 18.6 ms in every shot, so at least 99% of frames hit vsync, but this is not a no-dropped-frames result: every shot except day-garden had 1–2 frames over 50 ms (`longFrames` in `report.json`, counted in `render/metrics.ts`; cause not investigated). CPU time per frame is under 2.6 ms at p95 (p99 reaches 12 ms in the two whole-island shots). Close and medium views cost 4–7 ms GPU at p50 on a 5.8 Mpx buffer. **The whole-island views are the budget problem:** 10 ms GPU at p50 and about 20 ms at p95 (day-island, night-island, map-ortho), which is over a 60 Hz frame at DPR 2 even though the interval did not show it in this run. For comparison, the 64 × 64 island's day-island view was 1.1M triangles and 5.5 ms GPU p50; the 256 × 256 island is about five times the triangles. On the M2 host, expect whole-island views at DPR 2 to need adaptive DPR. Draw calls and triangles come from the sampled frame and include the shadow pass when that frame refreshed it (every other frame, or whenever the sun moves), so they swing between about 46 and 308 calls.

The capture loads the scene once before the first measured shot. Without that warm-up (measured in an earlier 120 Hz run), the first shot showed an interval p95 of 16.8 ms from cold caches and first-time shader compilation. The full table (seventeen shots) is in `assets/captures/0b-review/report.json`.

Its stream checks are superseded by the 9 December run above, which measures steps against the scene's own frame dt.

Budget levers, in order: shadow map size (`quality`), adaptive DPR (on by default, drops 0.25 steps below 30 fps), scatter density, and the forest instancing already in place. Triangle counts per asset are in the manifest.

## WebGL2 vs WebGPU/TSL

**Decision for 0B: stable `WebGLRenderer` (WebGL2).** Not measured: no WebGPU spike was run, so the trade-off below rests on documentation and our shader inventory, not benchmarks.

- **Compatibility.** WebGL2 runs in every desktop browser the observer targets. `WebGPURenderer` uses WebGPU where available and falls back to a WebGL2 backend otherwise, so switching would not lose reach. However, the three.js manual still describes the renderer as experimental, with possible missing features or lower performance than `WebGLRenderer` depending on the scene.
- **Port cost.** `WebGPURenderer` does not support `ShaderMaterial`, `RawShaderMaterial` or `onBeforeCompile`. That is exactly how our voxel material (`materials.ts`: sway, emissive, night grade) and the water and sky (`water.ts`) are written. Porting means rewriting those two files as node materials in TSL. Meshes, GLBs, the stream and everything else stay the same, because the material factory isolates shader code on purpose.
- **What WebGPU would buy here.** Compute-driven scatter and particles, cheaper many-light shading at night, and the new post-processing stack (SSGI would suit the diorama look). None of these is needed to hit the 0B bar. The scene is bound by fill, shadows and triangle count (5–8M triangles in the whole-island views, shadow pass included), not by draw calls: 46–308 calls.
- **Recommendation.** Stay on WebGL2 through Wave 1. Revisit with a time-boxed spike once `WebGPURenderer` leaves experimental status, or if we want SSGI-quality ambient light: port `materials.ts` and `water.ts` to TSL behind a flag, then compare GPU time with this capture tool.
