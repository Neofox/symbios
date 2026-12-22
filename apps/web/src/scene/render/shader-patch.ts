/** Replaces the one place `find` stands in a shader. A three.js upgrade that moves it fails loudly here, not as a missing effect. */
export function patchOnce(source: string, find: string, to: string): string {
  const at = source.indexOf(find);
  if (at < 0 || source.indexOf(find, at + 1) >= 0) throw new Error(`shader patch: expected exactly one ${JSON.stringify(find)}`);
  return source.slice(0, at) + to + source.slice(at + find.length);
}
