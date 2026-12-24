// The portable Songbook reads only its embedded collection and local files.
import { parse } from "@symbios/contracts";
import { Flute } from "../src/scene/dev/flute.ts";
import { readScore } from "../src/scene/dev/scores.ts";
import { Songbook } from "../src/scene/dev/songbook.ts";

const data = JSON.parse(document.querySelector("#collection")!.textContent!);
const scores = Array.from(data.scores, row => readScore(JSON.stringify(row)));
const flute = new Flute(true);
const book = new Songbook(document.body, scores, parse("ClockRules", data.clock), flute, () => { flute.on = !flute.on; });
document.querySelector("main button")!.addEventListener("click", () => book.show());
document.querySelector("#songbook-title")!.lastChild!.textContent = document.title;
book.show();
function draw(now: number) {
  flute.frame(book.frame(now));
  requestAnimationFrame(draw);
}
requestAnimationFrame(draw);
