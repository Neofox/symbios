import { expect, it, vi } from "vitest";
import { SoundDevice } from "./sound-device.ts";

function context() {
  const ctx = {
    currentTime: 0, state: "suspended", onstatechange: null as (() => void) | null,
    close: vi.fn(async () => { ctx.state = "closed"; }),
    suspend: vi.fn(async () => { ctx.state = "suspended"; }),
    resume: vi.fn(async () => { ctx.state = "running"; }),
  };
  return ctx;
}

it("keeps the speaker off until a gesture succeeds and retries on the same device", async () => {
  const ctx = context(), make = vi.fn(() => ctx as unknown as AudioContext);
  const device = new SoundDevice(false, make);
  const changed = vi.fn();
  device.addEventListener("change", changed);
  device.wake();
  expect(make).not.toHaveBeenCalled();
  ctx.resume.mockRejectedValueOnce(new Error("blocked"));
  device.enabled = true;
  device.wake();
  await Promise.resolve();
  expect(device.on).toBe(false);
  device.wake();
  ctx.onstatechange!();
  expect(changed).toHaveBeenCalledOnce();
  expect(device.on).toBe(true);
  expect(make).toHaveBeenCalledOnce();
});

it("never brings back a muted device, even if it was resuming in another tab", async () => {
  const first = context(), second = context();
  const make = vi.fn().mockReturnValueOnce(first).mockReturnValueOnce(second);
  const device = new SoundDevice(true, make);
  const pending = Promise.withResolvers<void>();
  first.resume.mockReturnValueOnce(pending.promise);
  device.wake();
  device.visibility(true);
  device.enabled = false;
  pending.resolve();
  await pending.promise;
  device.visibility(false);
  device.wake();
  expect(device.use(true)).toBeUndefined();
  expect(first.close).toHaveBeenCalledOnce();
  expect(first.resume).toHaveBeenCalledOnce();
  device.enabled = true;
  device.wake();
  expect(device.use(true)).toBe(second);
  expect(second.resume).toHaveBeenCalledOnce();
});

it("stays awake for ambience between performances, suspends when hidden and recovers on return", async () => {
  const ctx = context(), device = new SoundDevice(true, () => ctx as unknown as AudioContext);
  device.wake();
  for (; ctx.currentTime < 30; ctx.currentTime++) {
    device.use(false);
    device.use(true);
  }
  expect(ctx.suspend).not.toHaveBeenCalled();
  device.visibility(true);
  device.use(true);
  device.wake();
  expect(ctx.state).toBe("suspended");
  device.visibility(false);
  expect(ctx.state).toBe("running");
  expect(ctx.resume).toHaveBeenCalledTimes(2);
});

it("leaves the viewer usable if no audio device can open", () => {
  const device = new SoundDevice(true, () => { throw new Error("unavailable"); });
  device.wake();
  expect(device.on).toBe(false);
  expect(device.use(true)).toBeUndefined();
});
