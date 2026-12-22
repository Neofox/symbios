// One page load: cold load, then five views held 10 s each (2.5 s settle, 7.5 s sampled).
const p = await openTab('http://127.0.0.1:PORT/README.md', { background: true });
await p.setViewportSize({ width: 1920, height: 1080 });
await p.goto('http://127.0.0.1:PORT/?stream=day&rate=2&view=island&hud=0&quality=high&dpr=1');
await p.waitForFunction(() => window.symbios?.scene.entities.creature('ent_000001')?.current, null, { timeout: 30000, polling: 'raf' });
const cold = await p.evaluate(() => Math.round(performance.now()));
const views = [];
for (const key of ['1', '3', '4', '6', '9']) {
  await p.keyboard.press(key);
  await p.wait(2500);
  await p.evaluate(() => window.symbios.scene.metrics.reset());
  await p.wait(7500);
  views.push(await p.evaluate((key) => {
    const { scene, driver } = window.symbios;
    return { key, tick: driver.store.tick, view: [...scene.rig.cur.target, scene.rig.cur.height], contextLost: scene.renderer.getContext().isContextLost(), warnings: [...scene.lib.warnings, ...scene.entities.warnings], ...scene.metrics.snapshot(scene.renderer) };
  }, key));
}
return { side: 'SIDE', cold, views };
