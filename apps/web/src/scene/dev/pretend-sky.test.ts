import { type Environment, PhenomenonValues, validate } from "@symbios/contracts";
import { EnvironmentFixtures } from "@symbios/contracts/fixtures";
import { expect, it } from "vitest";
import { pretendSky } from "./pretend-sky.ts";

const env: Environment = EnvironmentFixtures["regional-weather"]!;
const reading = (e: Environment, name: string) => e.variables.find((v) => v.variable === name)?.value;

it("does nothing unless it is asked for something it knows", () => {
  for (const wanted of [null, "", "sunshine"]) expect(pretendSky(wanted)).toBeUndefined();
});

it("shows what is asked for, with its weather, in an environment that the world could have sent", () => {
  for (const p of PhenomenonValues) {
    const made = pretendSky(p)!(env);
    expect(made.phenomena).toEqual([p]);
    expect(validate("Environment", made).ok, p).toBe(true);
    expect(made.timeOfDay).toBe(env.timeOfDay);
  }
  const storm = pretendSky("thunder")!(env);
  expect(reading(storm, "precipitation_rate")).toBeGreaterThanOrEqual(10);
  expect(reading(storm, "air_temperature")).toBeGreaterThanOrEqual(6);
  expect(reading(pretendSky("northern_lights")!(env), "air_temperature")).toBeLessThan(0);
  expect(pretendSky("fog,rainbow")!(env).phenomena).toEqual(["fog", "rainbow"]);
});

it("takes everything away for none, and answers with one object while the world's stays the same", () => {
  const none = pretendSky("none")!, given = { ...env, phenomena: ["fog" as const] };
  expect(none(given).phenomena).toBeUndefined();
  expect(none(given)).toBe(none(given));
  expect(none({ ...given })).not.toBe(none(given));
});
