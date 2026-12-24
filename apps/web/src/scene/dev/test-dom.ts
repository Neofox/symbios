/**
 * Just enough of a page for the tests of a card that builds its own elements, as they run without a browser.
 * It keeps every piece of markup that was set, so that a test can show that no untrusted text was in one.
 */
export class FakeElement {
  readonly tagName: string;
  readonly markup: string[];
  className = "";
  hidden = false;
  disabled = false;
  readOnly = false;
  value = "";
  tabIndex = -1;
  scrollTop = 0;
  scrollHeight = 0;
  clientHeight = 0;
  ariaInvalid: string | null = null;
  readonly dataset: Record<string, string> = {};
  readonly attributes = new Map<string, string>();
  readonly style = { setProperty() {} };
  parent: FakeElement | undefined;
  children: FakeElement[] = [];
  #text = "";
  [name: string]: unknown;

  constructor(tagName: string, markup: string[]) {
    this.tagName = tagName;
    this.markup = markup;
  }

  get textContent(): string {
    return this.children.length ? this.children.map((c) => c.textContent).join("") : this.#text;
  }
  set textContent(text: string) {
    this.children = [];
    this.#text = text;
  }
  set innerHTML(html: string) {
    this.markup.push(html);
  }
  readonly classList = {
    toggle: (name: string, on: boolean) => {
      const names = new Set(this.className.split(" ").filter(Boolean));
      if (on) names.add(name);
      else names.delete(name);
      this.className = [...names].join(" ");
    },
    contains: (name: string) => this.className.split(" ").includes(name),
  };
  get childElementCount(): number {
    return this.children.length;
  }
  addEventListener(): void {}

  append(...children: FakeElement[]): void {
    for (const c of children) this.insertBefore(c, null);
  }
  insertBefore(child: FakeElement, before: FakeElement | null): void {
    child.remove();
    child.parent = this;
    this.children.splice(before ? this.children.indexOf(before) : this.children.length, 0, child);
  }
  replaceWith(other: FakeElement): void {
    this.parent!.insertBefore(other, this);
    this.remove();
  }
  remove(): void {
    if (this.parent) this.parent.children = this.parent.children.filter((c) => c !== this);
    this.parent = undefined;
  }
  get firstElementChild(): FakeElement | null {
    return this.children[0] ?? null;
  }
  get nextElementSibling(): FakeElement | null {
    const all = this.parent?.children ?? [];
    return all[all.indexOf(this) + 1] ?? null;
  }
  contains(other: FakeElement | null): boolean {
    for (let e = other ?? undefined; e; e = e.parent) if (e === this) return true;
    return false;
  }
  setAttribute(name: string, value: string): void {
    this.attributes.set(name, value);
  }
  focus(): void {
    (globalThis.document as unknown as FakeDocument).activeElement = this;
  }

  /** Everything under it with this class or tag. */
  all(what: string): FakeElement[] {
    return this.children.flatMap((c) => [...(c.tagName === what || c.className.split(" ").includes(what) ? [c] : []), ...c.all(what)]);
  }
}

export interface FakeDocument {
  readonly markup: string[];
  activeElement: FakeElement | null;
  hidden: boolean;
  createElement(tag: string): FakeElement;
  addEventListener(): void;
}

export function fakeDocument(): FakeDocument {
  const markup: string[] = [];
  return { markup, activeElement: null, hidden: false, createElement: (tag) => new FakeElement(tag, markup), addEventListener() {} };
}
