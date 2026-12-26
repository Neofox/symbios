#!/usr/bin/env node
// Runs what proves the creature foundations
// (docs/superpowers/specs/2026-12-23-creature-foundations-design.md) and prints
// one line for each proof. No model is ever asked.
//
//   node scripts/creature-proofs.mjs            every proof, some six minutes
//   node scripts/creature-proofs.mjs 3 16       these alone
//   node scripts/creature-proofs.mjs --trips    also records both trips anew, for proof 1
//
// Proof 3 also runs against Postgres when SYMBIOS_TEST_DATABASE_URL is set. The
// exit code is zero only if every test ran and passed.
import { spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const PROOFS = [
  [1, "The world needs no mind", [["internal/world", "TestCheckpoint20Island|TestAnEmptyWorldHasADoor|TestADoorOpensOnceAtTheStart"]]],
  [2, "One key, one creature", [["internal/api", "TestOnlyTheKeyOpensTheDoor|TestAMindActsForItsOwnCreatureOnly"]]],
  [3, "A mind that dies loses nothing", [["internal/mind/live", "TestDyingLosesNothing.*"]]],
  [4, "The body dozes and wakes", [["internal/world", "TestABodyDozesWhenItsMindHasBeenAwayLongEnough|TestAShortGapAndARunningActionKeepTheBodyAwake"], ["internal/runtime", "TestPresenceIsReplayed|TestARestartFindsEveryMindGone"]]],
  [5, "The same start gives the same life", [["internal/mind", "TestTheSameStartGivesTheSameLife"], ["cmd/worldlab", "TestALifeIsRecordedAndProven"]]],
  [6, "It learns only by living", [["internal/mind", "TestItKnowsOnlyWhatItTried|TestAnIdeaIsNoKnowledge"], ["internal/api", "TestAMindLearnsFoodByTasting"]]],
  [7, "It forgets in bounds", [["internal/mind", "TestItForgetsInBounds"]]],
  [8, "Character shows", [["internal/mind", "TestCharacterShows"]]],
  [9, "Money cannot run away", [["internal/mind/models", "TestMoneyCannotRunAway"]]],
  [10, "The panel tells the truth and keeps the secret", [["internal/mind", "TestThePanelTellsTheTruth|TestThePanelKeepsTheSecret"]]],
  [11, "Every layer does its share", [["internal/mind", "TestEveryLayerDoesItsShare"]]],
  [12, "A skill is really learned", [["internal/mind", "TestASkillIsReallyLearned"]]],
  [13, "It moves without losing itself", [["internal/mind/live", "TestItMovesWithoutLosingItself"]]],
  [14, "Its hands can do everything", [["internal/mind", "TestItsHandsCanDoIt"]]],
  [15, "Its thoughts lead", [["internal/mind", "TestItsThoughtsLead"]]],
  [16, "It expresses itself", [["internal/mind", "TestItExpressesItself|TestItBuildsHigh|TestItDrawsWhenItBegins"]]],
  [17, "Letters go both ways", [["internal/mind", "TestLettersGoBothWays|TestTheBellNeedsNoThought"], ["internal/api", "TestAVisitorsLetter|TestLettersAreRefused"]]],
  [18, "It is not always busy", [["internal/mind", "TestItIsNotAlwaysBusy|TestItGoesFishing|TestWhatEndsItsRest|TestItLightsAFire"], ["internal/world", "TestAHouseKeepsTheColdOut|TestACampfire|TestWhatALineBringsUp"]]],
  [19, "Its computer reaches nobody", [["internal/mind", "TestItSitsAtItsMachine|TestAMachineInABadMood|TestItsMachineKeepsTheSecret|TestPagesAndPublishing"], ["internal/gatekeeper", "TestWhoMayAsk|TestWhatCannotBe|TestTheMachineIsNotTrusted|TestReadingAPage|TestPublishing|TestOnlyOneRepository"]]],
  [20, "Its body needs little, and the island has one weather", [["internal/world", "TestNeedsFallSlowly|TestWeather.*Streams|TestOneWeather.*"], ["internal/mind", "TestItLooksAfterItself|TestItSaysSoNowAndThen|TestItsHandsFeedIt"]]],
  [21, "It finds, keeps, writes and looks up", [["internal/world", "TestAChest.*|TestABookGrowsPageByPage|TestThingsTurnUp|TestTheKernelTakesFinds|TestWhatTheSkyShows"], ["internal/mind", "TestItKeepsThingsInAChest|TestFoodInAChest|TestItFindsWhatLiesAbout|TestItWritesABook|TestItLooksUp|TestItGetsUpForTheNightSky"]]],
  [22, "It has drive", [["internal/mind", "TestItDoesNotSitAboutAllDay|TestItThinksUpAProject|TestItGetsOutOfItsFurniture"]]],
  [23, "A dog can be won over, and a room can be warm", [["internal/world", "TestADog.*|TestAStrangeDogKeepsItsDistance|TestWhatAFriendDoes|TestDealingWithAnimals|TestAStoveKeepsARoomWarm"], ["internal/mind", "TestItWinsTheDogOver|TestItLeavesAShyDogInPeace|TestItLightsTheStove"]]],
  [24, "Things want looking after, and an old light can shine again", [["internal/world", "TestAToolWearsOut|TestDiggingWearsTheSpade|TestFoodGoesOff|TestNothingGoesOffWhileItDozes|TestHensLayEggs|TestTheLighthouseIsRestored|TestAnImpossibleRestoration|TestMapsLeadToSomething|TestNothingStandsWhereTheTowerWillBe|TestAChestKeepsWhileItDozes"], ["internal/mind", "TestItBuildsUpTheLighthouse|TestItHearsThatAToolIsWornOut|TestItLearnsThatFoodGoesOff|TestItReadsAMap|TestItTakesAnEgg"]]],
  [25, "A boat trades", [["internal/world", "TestABoat.*|TestAnImpossibleBoat"], ["internal/mind", "TestItTradesWithTheBoat|TestNoBoatAndNoBread|TestTheBoatIsKnownForOneVisit"]]],
  [26, "A songbook and a place to paint", [["internal/mind", "TestSongbook.*|TestPainting.*"], ["internal/api", "TestPerformances.*"]]],
  [27, "Living landmarks and salvage", [
    ["internal/world", "TestLandmarkApproaches|TestLandmarkGrowth|TestW6IslandRecipeActions"],
    ["internal/mind", "TestHoneyFromTheHive|TestSalvageTheWreck|TestSalvageNeedsSeveralPlaces|TestItOnlyQuarriesLooseMaterials|TestGatheringReachIsNotEatingReach|TestRoomForEverythingInACrate|TestWalksBackForWhatItSaw|TestAnOakNeedsTheRightTool|TestItSparesWhatCouldBeGathered|TestTimeWatchingALandmarkCountsWhenItGetsThere|TestSetDownAwayFromAWideLandmark"],
  ]],
];
const TRIPS = [
  ["home", "docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl"],
  ["workshop", "docs/superpowers/evidence/2026-12-15-w6/commands.jsonl"],
];

const args = process.argv.slice(2);
const only = args.filter((a) => /^\d+$/.test(a)).map(Number);
const chosen = PROOFS.filter(([n]) => only.length === 0 || only.includes(n));
if (chosen.length === 0 || args.some((a) => a !== "--trips" && !/^\d+$/.test(a))) {
  console.error("usage: node scripts/creature-proofs.mjs [--trips] [number …]");
  process.exit(2);
}

const run = (cmd, argv, cwd = ".") =>
  new Promise((done) => {
    let out = "";
    const p = spawn(cmd, argv, { cwd, stdio: ["ignore", "pipe", "pipe"] });
    p.stdout.on("data", (d) => (out += d));
    p.stderr.on("data", (d) => (out += d));
    p.on("error", (e) => done({ code: 1, out: String(e) }));
    p.on("close", (code) => done({ code: code ?? 1, out }));
  });

const dir = mkdtempSync(join(tmpdir(), "creature-proofs-"));
process.on("exit", () => rmSync(dir, { recursive: true, force: true }));
const began = Date.now();
const packages = [...new Set(chosen.flatMap(([, , parts]) => parts.map(([pkg]) => pkg)))];
const binary = (pkg) => join(dir, pkg.replaceAll("/", "-"));
for (const pkg of packages) {
  const built = await run("go", ["test", "-c", "-o", binary(pkg), `./${pkg}`]);
  if (built.code !== 0) {
    console.error(built.out);
    process.exit(1);
  }
}

// One proof at a time is slow, and all at once would crowd each other out.
const results = new Map();
const queue = [...chosen];
const worker = async () => {
  for (let next = queue.shift(); next; next = queue.shift()) {
    const [n, , parts] = next;
    let ok = true, passed = 0, skipped = 0, log = "";
    const since = Date.now();
    for (const [pkg, tests] of parts) {
      const r = await run(binary(pkg), ["-test.v", "-test.timeout", "10m", "-test.parallel", "3", "-test.run", `^(${tests})$`], pkg);
      const count = (word) => (r.out.match(new RegExp(`^--- ${word}`, "gm")) ?? []).length;
      passed += count("PASS");
      skipped += count("SKIP");
      ok &&= r.code === 0 && count("PASS") > 0;
      log += r.code === 0 ? "" : r.out;
    }
    results.set(n, { ok, passed, skipped, log, seconds: (Date.now() - since) / 1000 });
  }
};
await Promise.all([worker(), worker(), worker()]);

if (args.includes("--trips")) {
  await run("go", ["build", "-o", join(dir, "worldlab"), "./cmd/worldlab"]);
  for (const [name, commands] of TRIPS) {
    const out = join(dir, name);
    const made = await run(join(dir, "worldlab"), [name, "-seed", "20261207", "-commands", commands, "-out", out]);
    const checked = made.code === 0 ? await run(join(dir, "worldlab"), [`verify-${name}`, "-out", out]) : made;
    const r = results.get(1);
    if (r) r.trips = `${r.trips ?? ""} ${name} trip ${checked.code === 0 ? "verified" : "FAILED"}`;
    if (r && checked.code !== 0) [r.ok, r.log] = [false, r.log + checked.out];
  }
}

let failed = 0;
for (const [n, title] of chosen) {
  const r = results.get(n);
  if (!r.ok) failed++;
  console.log(`${r.ok ? "ok  " : "FAIL"} ${String(n).padStart(2)}  ${title.padEnd(48)} ${r.passed} passed${r.skipped ? `, ${r.skipped} skipped` : ""}${r.trips ?? ""}, ${r.seconds.toFixed(0)} s`);
  if (!r.ok) console.log(r.log.split("\n").filter((l) => /--- FAIL|_test\.go|panic|error/i.test(l)).slice(0, 12).join("\n"));
}
console.log(`${chosen.length - failed} of ${chosen.length} proofs hold, in ${((Date.now() - began) / 1000).toFixed(0)} s`);
process.exit(failed ? 1 : 0);
