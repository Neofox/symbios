import type { ClockRules, Environment, WaterBody } from "@symbios/contracts";

export function calendarLabel(millis: number, clock: Pick<ClockRules, "dayLengthMillis" | "startTimeOfDay">, yearDays: number): string {
  const days = Math.floor(millis / clock.dayLengthMillis + clock.startTimeOfDay);
  return `Year ${1 + Math.floor(days / yearDays)} · Day ${1 + days % yearDays}`;
}

const liters = new Intl.NumberFormat("en-US");
type Pool = Pick<WaterBody, "id" | "kind" | "volumeLiters" | "levelMm" | "falls">;

function levelAndVolume(pool: Pool | undefined): string | undefined {
  if (pool?.volumeLiters === undefined) return undefined;
  return `${(pool.levelMm / 1000).toFixed(3)} m · ${liters.format(pool.volumeLiters)} L`;
}

// The breach bookmark follows the G2 dig. The ID assigned to a split pool
// depends on history, so identify it by its outlet, never by a generated ID.
function breachReading(water: readonly Pool[] | undefined, lake: Pool | undefined) {
  const pocket = water?.find((b) => b !== lake && b.falls.some(({ at }) => at.x === 419 && at.y === 26 && at.z === 202));
  if (pocket?.volumeLiters === undefined) return undefined;
  const feeds = (b: Pool) => b.falls.some((f) => f.to === pocket.id);
  const link = lake && feeds(lake) ? "linked to lake" : water?.some(feeds) ? "connected" : "isolated";
  return `${liters.format(pocket.volumeLiters)} L · ${link}`;
}

/** Only observer projections. A missing weather channel isn't a zero reading. */
export function readings(env: Environment | undefined, water: readonly Pool[] | undefined) {
  const values = new Map(env?.variables.map((v) => [v.variable, v.value]));
  const cloud = values.get("cloud_cover");
  const temp = values.get("air_temperature");
  const rain = values.get("precipitation_rate");
  const wind = values.get("wind_speed");
  const humidity = values.get("humidity");
  const lake = water?.find((b) => b.id === "wb_lake");
  return {
    region: env?.region && env.region[0]!.toUpperCase() + env.region.slice(1),
    condition: env?.seasonalCondition?.replace("_", " & "),
    temp: temp !== undefined ? `${temp.toFixed(1)} °C` : undefined,
    rain: rain !== undefined ? `${rain} mm/h` : undefined,
    cloud: cloud !== undefined ? `${Math.round(cloud * 100)}%` : undefined,
    wind: wind !== undefined ? `${wind} m/s` : undefined,
    humidity: humidity !== undefined ? `${humidity}%` : undefined,
    light: env ? `${Math.round(env.daylight * 100)}%` : undefined,
    lake: levelAndVolume(lake),
    pond: levelAndVolume(water?.find((b) => b.id === "wb_pond")),
    breach: breachReading(water, lake),
  };
}
