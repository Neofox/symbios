const p = await openTab('http://127.0.0.1:PORT/README.md', { background: true });
await p.setViewportSize({ width: 1920, height: 1080 });
await p.goto('http://127.0.0.1:PORT/?stream=day&rate=2&view=island&hud=0&quality=high&dpr=1');
await p.waitForFunction(() => window.symbios?.scene.entities.creature('ent_000001')?.current, null, { timeout: 30000 });
await p.keyboard.press('1'); await p.wait(10000);
await p.keyboard.press('3'); await p.wait(10000);
await p.keyboard.press('4'); await p.wait(2500);
await p.evaluate(() => {
  const s = window.symbios.scene, D = (window.__d = { cpu: [], sync: [], render: [], shadow: [] });
  let sync = 0, render = 0, shadow = 0;
  const w = (o, k, f) => { const g = o[k].bind(o); o[k] = (...a) => { const t = performance.now(); const r = g(...a); f(performance.now() - t); return r; }; };
  w(s.entities, 'sync', d => sync = d);
  const rr = s.renderer.render.bind(s.renderer);
  s.renderer.render = (...a) => { shadow = s.renderer.shadowMap.needsUpdate ? 1 : 0; const t = performance.now(); rr(...a); render = performance.now() - t; };
  const e = s.metrics.endFrame.bind(s.metrics);
  s.metrics.endFrame = (c) => { D.cpu.push(c); D.sync.push(sync); D.render.push(render); D.shadow.push(shadow); e(c); };
});
await p.wait(7500);
return { side: 'SIDE', d: await p.evaluate(() => window.__d) };
