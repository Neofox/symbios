import { type Environment, type EnvironmentValue, type EnvironmentVariable, type Phenomenon, PhenomenonValues } from "@symbios/contracts";

/**
 * `sky=thunder,rainbow` on the development server: a sky to look at that the world does not have now. It
 * brings the weather that goes with it, and leaves the hour to `seek`. Nothing of it reaches the world.
 */

/** The weather in which the world would show each of them. */
const WEATHER: Record<Phenomenon, Partial<Record<EnvironmentVariable, number>>> = {
  thunder: { precipitation_rate: 16, cloud_cover: 0.97, wind_speed: 8, air_temperature: 14, humidity: 96 },
  fog: { precipitation_rate: 0, cloud_cover: 0.2, wind_speed: 0.4, air_temperature: 6, humidity: 97 },
  rainbow: { precipitation_rate: 1.2, cloud_cover: 0.4, wind_speed: 3, air_temperature: 13, humidity: 88 },
  shooting_stars: { precipitation_rate: 0, cloud_cover: 0.04, wind_speed: 1.5, air_temperature: 9, humidity: 60 },
  northern_lights: { precipitation_rate: 0, cloud_cover: 0.06, wind_speed: 1.5, air_temperature: -7, humidity: 60 },
};
const UNITS: Partial<Record<EnvironmentVariable, EnvironmentValue["unit"]>> = {
  precipitation_rate: "millimeters_per_hour", cloud_cover: "relative", wind_speed: "meters_per_second", air_temperature: "celsius", humidity: "percent",
};

/** What turns the world's environment into the wanted one, or nothing without a name that is known. `none` is a day without any. */
export function pretendSky(wanted: string | null): ((env: Environment) => Environment) | undefined {
  const names = wanted?.split(",") ?? [];
  const phenomena = PhenomenonValues.filter((p) => names.includes(p));
  if (!phenomena.length && !names.includes("none")) return undefined;
  const weather: Partial<Record<EnvironmentVariable, number>> = Object.assign({}, ...phenomena.map((p) => WEATHER[p]));
  let from: Environment | undefined, to: Environment | undefined;
  return (env) => {
    // Asked in every frame, it answers with the same object while the world's stays the same.
    if (env === from && to) return to;
    from = env;
    const { phenomena: _, ...rest } = env;
    const cloud = env.variables.find((v) => v.variable === "cloud_cover")?.value ?? 0;
    const kept = env.variables.filter((v) => weather[v.variable] === undefined);
    const made = Object.entries(weather).map(([variable, value]): EnvironmentValue => ({
      variable: variable as EnvironmentVariable, value, unit: UNITS[variable as EnvironmentVariable]!, source: "simulated", freshness: "fresh", updatedTick: env.variables[0]?.updatedTick ?? 0, mappingVersion: 1,
    }));
    // The same sun behind other clouds.
    const daylight = Math.min(1, (env.daylight / (1 - 0.75 * cloud)) * (1 - 0.75 * (weather.cloud_cover ?? cloud)));
    return (to = { ...rest, daylight, variables: [...kept, ...made], ...(phenomena.length ? { phenomena } : {}) });
  };
}
