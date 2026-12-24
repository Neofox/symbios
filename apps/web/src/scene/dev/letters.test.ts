import type { Letter } from "@symbios/contracts";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ObserverHttpError } from "../../observer.ts";
import { anyWaits, heard, LetterCard, lengthOf, Mailbox, MOST_WORDS, parseOpened, received, sheet, unopened, whyNotSent } from "./letters.ts";
import { fakeDocument, FakeElement, type FakeDocument } from "./test-dom.ts";

const clock = { stepMillis: 100, dayLengthMillis: 43_200_000, startTimeOfDay: 0.25 };
const pip = (id: number, more: Partial<Letter> = {}): Letter => ({ id, from: "creature", creatureId: "ent_000001", words: `From Pip ${id}`, writtenTick: id * 100, ...more });
const mine = (id: number, more: Partial<Letter> = {}): Letter => ({ id, from: "visitor", words: `To Pip ${id}`, writtenTick: id * 100, ...more });
const posted = (letter: Letter) => ({ tick: letter.writtenTick, payload: { type: "letter_posted", letter } }) as const;
const read = (tick: number, ...letterIds: number[]) => ({ tick, payload: { type: "letters_read", creatureId: "ent_000001", letterIds } }) as const;

const store = () => {
  const kept = new Map<string, string>();
  return { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) };
};
const settled = () => new Promise((done) => setTimeout(done));

describe("the letters that a page knows", () => {
  it("follows what the world says of them, in any order and twice over", () => {
    const one = heard([], posted(mine(1)));
    expect(heard(one, posted(mine(1)))).toBe(one);
    const two = heard(heard([], posted(pip(2))), posted(mine(1)));
    expect(two.map((l) => l.id)).toEqual([1, 2]);
    const known = heard(two, read(250, 1));
    expect(known[0]).toEqual({ ...mine(1), readTick: 250 });
    expect(heard(known, read(300, 1))).toBe(known);
    expect(heard(known, { tick: 1, payload: { type: "doze_changed", creatureId: "ent_000001", dozing: true, since: 1 } })).toBe(known);
  });

  it("keeps what an event told before the slower answer came", () => {
    const known = heard(heard([mine(1), mine(2)], read(300, 1)), posted(pip(3)));
    expect(received(known, [mine(1), mine(2)])).toEqual([{ ...mine(1), readTick: 300 }, mine(2), pip(3)]);
    // What the world let go of is gone here too.
    expect(received([mine(1), mine(2)], [mine(2)])).toEqual([mine(2)]);
  });

  it("raises the flag for a visitor's letter that nobody read, and for no other", () => {
    expect(anyWaits([])).toBe(false);
    expect(anyWaits([pip(1)])).toBe(false);
    expect(anyWaits([pip(1), mine(2)])).toBe(true);
    expect(anyWaits(heard([mine(2)], read(300, 2)))).toBe(false);
    expect(anyWaits(heard([mine(2), mine(3)], read(300, 2)))).toBe(true);
  });

  it("counts what the creature wrote since the last one that was opened here", () => {
    const letters = [pip(1), mine(2), pip(3), pip(4)];
    expect(unopened(letters, undefined)).toBe(3);
    expect(unopened(letters, parseOpened("3@300"))).toBe(1);
    expect(unopened(letters, parseOpened("4@400"))).toBe(0);
    // The one that was opened can be so old that the world let go of it.
    expect(unopened([pip(3), pip(4)], parseOpened("1@100"))).toBe(2);
    // A world that started over counts from 1 again.
    expect(unopened([pip(1, { writtenTick: 7 })], parseOpened("1@100"))).toBe(1);
    expect(unopened([pip(1)], parseOpened("9@900"))).toBe(1);
    expect([null, "", "x", "3", "3@", "-1@2"].map(parseOpened)).toEqual(Array(6).fill(undefined));
  });

  it("says in plain words why a letter did not go", () => {
    const of = (status: number) => whyNotSent(new ObserverHttpError(status, undefined), "Pip", 20);
    expect(of(409)).toBe("The letter box is full. Pip has 20 letters to read first, so try again later.");
    expect(of(404)).toContain("no letter box");
    expect(of(503)).toContain("stands still");
    expect(whyNotSent(new TypeError("Failed to fetch"), "Pip", 0)).toContain("Look above whether your letter arrived");
    for (const status of [400, 403, 404, 409, 500, 503]) expect(of(status)).not.toMatch(/\b\d{3}\b|HTTP|conflict/);
  });
});

describe("Mailbox", () => {
  it("asks once, and then follows the events", async () => {
    const changed = vi.fn();
    const box = new Mailbox({ letters: async () => [pip(1), mine(2)], postLetter: async () => mine(3) }, "wld_island", store(), changed);
    expect(box.state).toBe("loading");
    await box.load();
    expect([box.state, box.waiting, box.unopened]).toEqual(["ready", true, 1]);
    box.hear(read(300, 2));
    expect(box.waiting).toBe(false);
    expect(changed).toHaveBeenCalledTimes(2);
    box.hear(read(301, 2));
    expect(changed).toHaveBeenCalledTimes(2);
  });

  it("remembers in the browser which letters were opened", async () => {
    const kept = store();
    const open = async (letters: Letter[]) => {
      const box = new Mailbox({ letters: async () => letters, postLetter: async () => mine(9) }, "wld_island", kept, () => {});
      await box.load();
      return box;
    };
    const first = await open([pip(1), pip(2)]);
    first.open();
    expect(first.unopened).toBe(0);
    expect((await open([pip(1), pip(2)])).unopened).toBe(0);
    expect((await open([pip(1), pip(2), mine(3), pip(4)])).unopened).toBe(1);
  });

  it("forgets the letters of a world that started over, and asks again when no answer came", async () => {
    vi.useFakeTimers();
    try {
      const letters = vi.fn(async (): Promise<Letter[]> => { throw new Error("down"); });
      const box = new Mailbox({ letters, postLetter: async () => mine(9) }, "wld_island", store(), () => {});
      await box.load();
      expect(box.state).toBe("failed");
      letters.mockResolvedValue([mine(1)]);
      await vi.advanceTimersByTimeAsync(5000);
      expect([box.state, box.letters.length]).toEqual(["ready", 1]);
      letters.mockResolvedValue([]);
      await box.load(true);
      expect(box.letters).toEqual([]);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("LetterCard", () => {
  let page: FakeDocument, resized: () => void;
  beforeEach(() => {
    vi.stubGlobal("document", (page = fakeDocument()));
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    vi.stubGlobal("HTMLElement", FakeElement);
    vi.stubGlobal("ResizeObserver", class {
      constructor(told: () => void) { resized = told; }
      observe() {}
    });
  });
  afterEach(() => vi.unstubAllGlobals());
  const evil = '<img src=x onerror="alert(1)">';

  async function card(letters: Letter[], postLetter = vi.fn(async (_: string, l: { words: string; name?: string }): Promise<Letter> => mine(50, l))) {
    const box: Mailbox = new Mailbox({ letters: async () => letters, postLetter }, "wld_island", store(), () => shown.update());
    const openSong = vi.fn(), shown: LetterCard = new LetterCard(box, clock, () => {}, openSong);
    await box.load();
    const el = shown.el as unknown as FakeElement;
    const [words, name, send, answer, left] = [el.all("textarea")[0]!, el.all("input")[0]!, el.all("send")[0]!, el.all("answer")[0]!, el.all("top")[0]!.children[1]!];
    const submit = async () => {
      (el.all("form")[0]!.onsubmit as (e: object) => void)({ preventDefault() {} });
      await settled();
    };
    const write = (text: string) => {
      words.value = text;
      (words.oninput as () => void)();
    };
    return { box, shown, el, words, name, send, answer, left, submit, write, postLetter, openSong };
  }

  it("shows whose letter it is, and what became of a visitor's", async () => {
    const { shown, el } = await card([pip(1), mine(2, { name: "Jo", readTick: 9000 }), mine(3)]);
    shown.name = "Pip";
    const sheets = el.all("letter");
    expect(sheets.map((s) => s.className)).toEqual(["letter creature", "letter visitor", "letter visitor"]);
    expect(sheets.map((s) => s.all("who")[0]!.children[0]!.textContent)).toEqual(["Pip", "Jo", "You"]);
    expect(sheets.map((s) => s.all("fate")[0]?.textContent)).toEqual([undefined, "Read on day 1, 06:30", "Waiting to be read"]);
    expect(el.all("label")[0]!.textContent).toBe("Write to Pip");
    expect(el.all("form")[0]!.textContent).toContain("A letter is no order. Pip reads it when it next looks into the box, and does as it likes.");
  });

  it("puts every letter on the page as text only", async () => {
    const { el, shown } = await card([pip(1, { words: evil }), mine(2, { words: evil, name: evil })]);
    shown.name = evil;
    expect(el.all("letter").flatMap((s) => s.all("words")).map((w) => w.textContent)).toEqual([evil, evil]);
    expect(page.markup.join("")).not.toContain("<img");
    expect((sheet(pip(1, { words: evil }), evil, clock, vi.fn()) as unknown as FakeElement).textContent).toContain(evil);
    expect(page.markup.join("")).not.toContain("<img");
  });

  it("opens a performance only when the visitor presses the invitation in the creature's letter", async () => {
    const id = "cmd_song1234", words = `${evil}\nA tune for you.\n\n?song=${id}`;
    const { el, box, openSong } = await card([]);
    box.hear(posted(pip(1, { words })));
    const letter = el.all("letter")[0]!, button = letter.all("button")[0]!;
    expect(letter.all("words")[0]!.textContent).toBe(`${evil}\nA tune for you.`);
    expect(letter.textContent).not.toContain(id);
    expect(page.markup.join("")).not.toContain("<img");
    expect(button.textContent).toBe("Hear this tune");
    expect(openSong).not.toHaveBeenCalled();
    (button.onclick as () => void)();
    expect(openSong).toHaveBeenCalledExactlyOnceWith(id);
  });

  it("leaves visitor invitations, URLs and malformed or repeated suffixes as plain text", async () => {
    const line = "?song=cmd_song1234";
    const letters = [
      mine(1, { words: `A tune.\n\n${line}` }),
      ...[`https://example.org/${line}`, "?song=cmd_bad", `${line}&more`, `${line}\n`, `${line}\nMore`,
        `${line}\n\n${line}`, "?song=cmd_song%31%32%33%34", evil].map((s, i) => pip(i + 2, { words: `A tune.\n\n${s}` })),
      pip(20, { words: `A tune.\n${line}` }),
    ];
    const { el } = await card(letters);
    const sheets = el.all("letter");
    expect(sheets.map(s => s.all("words")[0]!.textContent)).toEqual(letters.map(l => l.words));
    expect(sheets.flatMap(s => [...s.all("button"), ...s.all("a")])).toHaveLength(0);
  });

  it("keeps the sheets that did not change, and turns one that was read", async () => {
    const { box, el } = await card([pip(1), mine(2)]);
    const [first, second] = el.all("letter");
    box.hear(read(9000, 2));
    box.hear(posted(pip(3)));
    const now = el.all("letter");
    expect(now).toHaveLength(3);
    expect(now[0]).toBe(first);
    expect(now[1]).not.toBe(second);
    expect(now[1]!.textContent).toContain("Read on");
    expect(now[2]!.textContent).toContain("From Pip 3");
    // The world lets go of the oldest ones.
    box.hear(posted(mine(4)));
    for (let id = 5; id <= 201; id++) box.hear(posted(pip(id)));
    expect(el.all("letter")).toHaveLength(200);
    expect(el.all("letter")[0]).toBe(now[1]);
  });

  it("opens the creature's letters only while the card is open", async () => {
    const { box, shown } = await card([pip(1)]);
    expect(box.unopened).toBe(1);
    shown.open = true;
    expect(box.unopened).toBe(0);
    box.hear(posted(pip(2)));
    expect(box.unopened).toBe(0);
    page.hidden = true;
    box.hear(posted(pip(3)));
    expect(box.unopened).toBe(1);
    page.hidden = false;
    shown.open = false;
    box.hear(posted(pip(4)));
    expect(box.unopened).toBe(2);
  });

  it("stays with the newest letter, unless somebody scrolled up", async () => {
    const { box, shown, el } = await card([pip(1)]);
    const log = el.all("page")[0]!;
    Object.assign(log, { scrollHeight: 900, clientHeight: 300 });
    shown.open = true;
    expect(log.scrollTop).toBe(900);
    log.scrollTop = 600;
    (log.onscroll as () => void)();
    Object.assign(log, { clientHeight: 250 });
    resized();
    expect(log.scrollTop).toBe(900);
    log.scrollTop = 100;
    (log.onscroll as () => void)();
    box.hear(posted(pip(2)));
    resized();
    expect(log.scrollTop).toBe(100);
  });

  it("closes with Escape, but not in the middle of a composed word, and gives the focus back", async () => {
    const { shown, el, words } = await card([]);
    const button = page.createElement("button");
    button.focus();
    shown.open = true;
    expect(page.activeElement).toBe(words);
    const press = (isComposing: boolean) => (el.onkeydown as (e: object) => void)({ key: "Escape", isComposing, stopPropagation() {} });
    press(true);
    expect(shown.open).toBe(true);
    press(false);
    expect(shown.open).toBe(false);
    expect(page.activeElement).toBe(button);
  });

  it("sends a letter, says so, and keeps the name", async () => {
    const { box, words, name, answer, submit, write, postLetter } = await card([]);
    write("  A drum it is.\nSoon.  ");
    name.value = " Jo ";
    await submit();
    expect(postLetter).toHaveBeenCalledWith("wld_island", { words: "A drum it is.\nSoon.", name: "Jo" });
    expect([words.value, answer.textContent, answer.dataset.kind]).toEqual(["", "It is in the box. The flag stays up until the creature has read it.", "good"]);
    expect([box.visitor, box.waiting, box.letters.length]).toEqual(["Jo", true, 1]);
  });

  it("sends nothing twice while the first one is on its way", async () => {
    const { promise, resolve } = Promise.withResolvers<Letter>();
    const { send, submit, write, postLetter, words } = await card([], vi.fn(() => promise));
    write("Hello");
    await submit();
    await submit();
    expect(postLetter).toHaveBeenCalledTimes(1);
    expect([send.disabled, words.readOnly, send.textContent]).toEqual([true, true, "Sending"]);
    resolve(mine(1));
    await settled();
    expect([send.disabled, words.readOnly, send.textContent]).toEqual([false, false, "Send"]);
  });

  it("keeps the letter in the field when the box is full", async () => {
    const full = vi.fn(async () => { throw new ObserverHttpError(409, { code: "conflict", message: "the letter box is full" }); });
    const { words, answer, submit, write } = await card([mine(1), mine(2)], full);
    write("One more");
    await submit();
    expect(words.value).toBe("One more");
    expect([answer.dataset.kind, answer.textContent]).toEqual(["failed", "The letter box is full. The creature has 2 letters to read first, so try again later."]);
  });

  it("counts characters near the end, and sends neither too much nor nothing", async () => {
    const { words, answer, left, submit, write, postLetter } = await card([]);
    await submit();
    expect([answer.textContent, words.ariaInvalid]).toEqual(["There is nothing in the letter yet.", "true"]);
    write("a".repeat(500));
    expect([left.textContent, words.ariaInvalid]).toEqual(["", null]);
    write("a".repeat(MOST_WORDS - 12));
    expect(left.textContent).toBe("12 left");
    // An emoji is one character to the world, and two to JavaScript.
    write("🥁".repeat(MOST_WORDS));
    expect(lengthOf("🥁")).toBe(1);
    expect(left.textContent).toBe("0 left");
    write("🥁".repeat(MOST_WORDS + 3));
    expect([left.textContent, left.className]).toEqual(["3 too many", "soft warn"]);
    await submit();
    expect(answer.textContent).toBe("The letter is 3 characters too long.");
    expect(postLetter).not.toHaveBeenCalled();
  });

  it("tells what there is while no letter is there", async () => {
    const box: Mailbox = new Mailbox({ letters: async () => { throw new Error("down"); }, postLetter: async () => mine(1) }, "wld_island", store(), () => shown.update());
    const shown: LetterCard = new LetterCard(box, clock, () => {}, vi.fn());
    const says = () => (shown.el as unknown as FakeElement).all("page")[0]!.children[0]!.textContent;
    expect(says()).toBe("The letters are on their way.");
    vi.useFakeTimers();
    await box.load();
    vi.useRealTimers();
    expect(says()).toContain("do not come through");
    const { el } = await card([]);
    expect(el.all("page")[0]!.children[0]!.textContent).toBe("No letters yet. Write the first one, or wait until the creature has something to say.");
  });
});
