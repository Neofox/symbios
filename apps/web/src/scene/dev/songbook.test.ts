import { resolveObjectURL } from "node:buffer";
import { ActionCommandFixtures } from "@symbios/contracts/fixtures";
import { afterEach, expect, it, vi } from "vitest";
import { Flute } from "./flute.ts";
import { PAGE_SIZE, performances, readScore, Replay, songLink } from "./scores.ts";
import { Songbook } from "./songbook.ts";
import { fakeDocument, FakeElement } from "./test-dom.ts";
import { tune } from "./test-tune.ts";

const command = ActionCommandFixtures["break-ice"]!;
const action = { kind: "play", itemType: "tool.flute", tune };
const saved = JSON.stringify({ ...command, action });
const drum = JSON.stringify({ ...command, commandId: "cmd_drum0001", action: { ...action, itemType: "tool.drum", tune: { ...tune, title: "<script>hello</script>" } } });
const { commandId, worldId } = command;
const url = "/v1/worlds/wld_island/performances";
const page = (...lines: string[]) => new Response(lines.join("\n") + "\n", { headers: { "Content-Type": "application/x-ndjson" } });

afterEach(() => vi.unstubAllGlobals());

it("accepts ordinary saved commands for either instrument and checks the same tune limits as the island", () => {
  expect(readScore(saved)).toEqual({ ...command, action });
  expect(readScore(drum).action.itemType).toBe("tool.drum");
  const score = (more: object) => JSON.stringify({ ...command, action: { ...action, tune: { ...tune, ...more } } });
  for (const bad of [
    "", "{}", JSON.stringify(command), JSON.stringify({ ...command, action: { ...action, itemType: "tool.axe" } }),
    score({ title: "\u0001" }), score({ notes: [{ eighths: 1 }] }), score({ notes: [{ eighths: 0 }] }),
    score({ notes: [...tune.notes, ...Array(20).fill({ eighths: 16 })] }), score({ extra: true }),
  ]) expect(() => readScore(bad)).toThrow();
});

it("keeps the full timeline including rests, resuming and seeking with a fresh player key", () => {
  const replay = new Replay(readScore(saved));
  expect(replay.frame(50)).toBeUndefined();
  expect(replay.duration).toBe(1600);
  replay.play(100);
  const first = replay.frame(600);
  expect(first).toMatchObject({ at: 500, tune, drum: false });
  replay.pause();
  expect(replay.frame(9000)).toBeUndefined();
  expect(replay.at).toBe(500);
  replay.play(9100);
  const resumed = replay.frame(9200);
  expect(resumed?.at).toBe(600);
  expect(resumed?.key).not.toBe(first?.key);
  replay.seek(580, 9200);
  expect(replay.frame(9200)?.key).not.toBe(resumed?.key);
  expect(replay.frame(10220)).toBeUndefined();
  expect(replay.playing).toBe(false);
  replay.play(11000);
  expect(replay.frame(11000)?.at).toBe(0);
});

it("requests only pages or a single validated command id, and leaves private URL parameters out of a link", async () => {
  const signal = new AbortController().signal;
  const get = vi.fn().mockResolvedValueOnce(page(drum, saved)).mockResolvedValueOnce(page()).mockResolvedValueOnce(page(saved));
  vi.stubGlobal("fetch", get);
  expect(await performances(worldId, {}, signal)).toEqual([readScore(drum), readScore(saved)]);
  expect(await performances(worldId, { before: commandId }, signal)).toEqual([]);
  expect(await performances(worldId, { commandId }, signal)).toEqual([readScore(saved)]);
  await expect(performances(worldId, { commandId: "bad" }, signal)).rejects.toThrow();
  expect(get.mock.calls.map(([u]) => u)).toEqual([url, url + "?before=" + commandId, url + "?commandId=" + commandId]);
  expect(songLink("https://example.com/view/?a=private#token", commandId)).toBe("https://example.com/view/?song=" + commandId);
});

it("rejects mismatched, missing, malformed and duplicate archive entries", async () => {
  const signal = new AbortController().signal, get = vi.fn();
  vi.stubGlobal("fetch", get);
  for (const response of [page(drum), page(), page(saved, saved), page(saved, "{}"), new Response(null, { status: 404 })]) {
    get.mockResolvedValueOnce(response);
    await expect(performances(worldId, { commandId }, signal)).rejects.toThrow();
  }
  get.mockResolvedValueOnce(page(saved));
  await expect(performances("wld_other", {}, signal)).rejects.toThrow();
  get.mockResolvedValueOnce(page(saved));
  await expect(performances(worldId, { before: commandId }, signal)).rejects.toThrow();
  get.mockResolvedValueOnce(page(...Array<string>(PAGE_SIZE + 1).fill(saved)));
  await expect(performances(worldId, {}, signal)).rejects.toThrow();
});

function viewer(source: ConstructorParameters<typeof Songbook>[1] = worldId) {
  const doc = fakeDocument(), downloads: FakeElement[] = [];
  class Element extends FakeElement {
    insertAdjacentHTML(_: string, html: string) { this.markup.push(html); }
    replaceChildren(...children: FakeElement[]) { this.textContent = ""; this.append(...children); }
    click() { if (this.tagName === "a") downloads.push(this); }
    showModal() { this.open = true; }
    close() { this.open = false; (this.onclose as () => void)(); }
  }
  doc.createElement = tag => new Element(tag, doc.markup);
  vi.stubGlobal("document", doc);
  const root = doc.createElement("body"), flute = new Flute(false, () => { throw new Error("No audio device in a test"); });
  vi.spyOn(flute, "wake").mockImplementation(() => {});
  const book = new Songbook(root as unknown as HTMLElement, source, { startTimeOfDay: 0.25, stepMillis: 100, dayLengthMillis: 43_200_000 }, flute, () => { flute.on = !flute.on; });
  const btn = (label: string) => root.all("button").find(b => b.textContent === label || b.attributes.get("aria-label") === label)!;
  const click = (label: string) => (btn(label).onclick as () => void)();
  const open = (file: File) => {
    const picker = root.all("input").find(i => i.type === "file")!;
    picker.files = [file];
    (picker.onchange as () => void)();
  };
  return { root, book, btn, click, open, downloads };
}

it("opens a deep link without autoplay, respects mute and stops playback when closing", async () => {
  const get = vi.fn().mockResolvedValueOnce(page(saved)).mockResolvedValueOnce(page(drum));
  vi.stubGlobal("fetch", get);
  const { root, book, btn, click } = viewer();
  book.show("cmd_drum0001");
  await vi.waitFor(() => expect(root.textContent).toContain("<script>hello</script>"));
  expect(root.markup.join("")).not.toContain("<script>");
  expect(book.frame(performance.now())).toBeUndefined();
  expect(btn("Play").disabled).toBe(true);
  click("Sound");
  expect(btn("Play").disabled).toBe(false);
  click("Play");
  expect(book.frame(performance.now())?.drum).toBe(true);
  click("Stop");
  expect(book.frame(performance.now())).toBeUndefined();
  click("Play");
  click("Close songbook");
  expect(book.open).toBe(false);
  expect(book.frame(performance.now())).toBeUndefined();
});

it("keeps a local file private even if its id matches an island performance or a page arrives later", async () => {
  const pending = Promise.withResolvers<Response>();
  const get = vi.fn().mockReturnValueOnce(pending.promise);
  vi.stubGlobal("fetch", get);
  const { root, book, btn, open } = viewer();
  book.show();
  open(new File([saved], "score.json"));
  await vi.waitFor(() => expect(root.textContent).toContain("From this device"));
  pending.resolve(page(saved));
  await vi.waitFor(() => expect(root.all("tunes")[0]!.childElementCount).toBe(1));
  expect(btn("Copy link").hidden).toBe(true);
  expect(root.all("tunes")[0]!.children[0]!.attributes.get("aria-current")).toBe("false");
  open(new File([JSON.stringify(command)], "other.json"));
  await vi.waitFor(() => expect(root.textContent).toContain("Couldn’t open that file"));
  expect(get).toHaveBeenCalledTimes(1);
});

it("downloads a reusable score and shares only a clean link to the selected performance", async () => {
  const { root, book, click, downloads } = viewer(), writeText = vi.fn();
  vi.stubGlobal("navigator", { clipboard: { writeText } });
  vi.stubGlobal("location", { href: "https://example.com/?other=parameter" });
  vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(page(saved)));
  book.show();
  await vi.waitFor(() => expect(root.all("player")[0]!.hidden).toBe(false));
  click("Save score");
  expect(downloads).toHaveLength(1);
  const file = downloads[0]!;
  expect(file.download).toBe(commandId + ".json");
  expect(readScore(await resolveObjectURL(String(file.href))!.text())).toEqual(readScore(saved));
  click("Copy link");
  expect(writeText).toHaveBeenCalledWith("https://example.com/?song=" + commandId);
});

it("loads earlier tunes without losing the selection, then refreshes after a performance finishes", async () => {
  const { root, book, click, btn } = viewer();
  const rows = Array.from({ length: PAGE_SIZE }, (_, i) => JSON.stringify({ ...command, commandId: `cmd_perf${String(i).padStart(4, "0")}`, action }));
  const get = vi.fn().mockResolvedValueOnce(page(...rows)).mockResolvedValueOnce(page(drum)).mockResolvedValueOnce(page(saved));
  vi.stubGlobal("fetch", get);
  book.show();
  const list = root.all("tunes")[0]!;
  await vi.waitFor(() => expect(list.childElementCount).toBe(PAGE_SIZE));
  click("Earlier tunes");
  await vi.waitFor(() => expect(list.childElementCount).toBe(PAGE_SIZE + 1));
  expect(btn("Earlier tunes").hidden).toBe(true);
  expect(list.children[0]!.attributes.get("aria-current")).toBe("true");
  expect(get.mock.calls[1]![0]).toBe(url + "?before=cmd_perf0031");
  book.hear({ payload: { type: "action_status_changed", kind: "play", status: "completed", commandId, issuer: "mind" } } as Parameters<Songbook["hear"]>[0]);
  expect(book.fresh).toBe(1);
  click("New tunes");
  await vi.waitFor(() => expect(book.fresh).toBe(0));
  expect(list.childElementCount).toBe(1);
});

it("replays a standalone collection without requests or island links", () => {
  const get = vi.fn();
  vi.stubGlobal("fetch", get);
  const { book, root, btn, click } = viewer([readScore(saved), readScore(drum)]);
  book.show();
  expect(root.all("tunes")[0]!.childElementCount).toBe(2);
  expect(btn("Refresh").hidden).toBe(true);
  expect(btn("Copy link").hidden).toBe(true);
  expect(book.frame(performance.now())).toBeUndefined();
  click("Sound");
  click("Play");
  expect(book.frame(performance.now())?.drum).toBe(false);
  expect(get).not.toHaveBeenCalled();
});
