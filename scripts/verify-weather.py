"""Check the two-year W2 island run: python3 scripts/verify-weather.py CSV SUMMARY."""

import argparse
import csv
import json
import math
import sys
from dataclasses import dataclass, field
from pathlib import Path

REGIONS = ("northwest", "northeast", "southwest", "southeast")
LEDGER = ("springOut", "seaIn", "seaOut", "inputIn")


@dataclass
class Season:
    samples: int = 0
    temperature_sum: float = 0.0
    daylit_samples: int = 0
    warm_samples: int = 0


@dataclass
class RegionalYear:
    summer: Season = field(default_factory=Season)
    winter: Season = field(default_factory=Season)
    cloudy: int = 0
    conditions: set = field(default_factory=set)
    peak_rain: float = 0.0


def require(condition, message):
    if not condition:
        raise ValueError(message)


def verify(samples, summary):
    clock, climate = summary["clock"], summary["climate"]
    step, day = clock["stepMillis"], clock["dayLengthMillis"]
    require((step, day, clock["startTimeOfDay"]) == (100, 43_200_000, 0.25),
            "expected the installed 12-hour day, 100 ms step and 06:00 start")
    require((climate["yearLengthDays"], climate["axialTiltDegrees"], climate["latitudeDegrees"],
             climate["regionLayout"]) == (60, 25, 40, "quadrants"), "unexpected island climate")
    year = day * climate["yearLengthDays"] // step
    ticks, period = summary["ticks"], summary["sampleEveryTicks"]
    # One observation at every weather update sees the rate for the next interval.
    require(ticks == 2 * year and period == 3000, "expected two years sampled every 3,000 ticks")
    latitude, tilt = map(math.radians, (climate["latitudeDegrees"], climate["axialTiltDegrees"]))

    groups = {(y, r): RegionalYear() for y in (1, 2) for r in REGIONS}
    last_ledger = (0, 0, 0, 0)
    last_rain = 0
    credited_years = set()
    for tick in range(0, ticks + 1, period):
        elapsed = tick * step
        local = elapsed + day // 4
        day_phase = (local % day) / day
        year_phase = (local % (year * step)) / (year * step)
        # Independent horizontal irradiance from the latitude, hour angle and declination.
        declination = math.asin(math.sin(tilt) * math.sin(math.tau * year_phase))
        expected_clear = max(0.0, math.sin(latitude) * math.sin(declination)
                             + math.cos(latitude) * math.cos(declination) * math.cos(math.tau * (day_phase - 0.5)))
        summer = 0.125 <= year_phase < 0.375
        winter = 0.625 <= year_phase < 0.875
        this_ledger = None
        max_rain = 0
        for region in REGIONS:
            row = next(samples, None)
            where = f"tick {tick}, {region}"
            require(row is not None and int(row["tick"]) == tick and row["region"] == region
                    and int(row["simMillis"]) == elapsed, f"{where}: missing or misplaced sample")
            require(abs(float(row["dayFraction"]) - day_phase) < 1e-12 and
                    abs(float(row["yearFraction"]) - year_phase) < 1e-12, f"{where}: calendar phase")
            clear, light, cloud = (float(row[key]) for key in ("clearDaylight", "daylight", "cloudCover"))
            require(abs(clear - expected_clear) <= 0.000500001, f"{where}: clear-sky light")
            require(0 <= light <= clear <= 1 and 0 <= cloud <= 1 and
                    abs(light - clear * (1 - 0.75 * cloud)) < 1e-12, f"{where}: cloud attenuation")
            rain, temperature = float(row["rainMmPerHour"]), float(row["temperatureC"])
            require(0 <= rain <= 44 and math.isfinite(temperature), f"{where}: invalid weather")
            max_rain = max(max_rain, rain)
            ledger = tuple(int(row[key]) for key in LEDGER)
            if this_ledger is None:
                this_ledger = ledger
            require(ledger == this_ledger, f"{where}: inconsistent global ledger")
            if tick < ticks:
                group = groups[(1 + tick // year, region)]
                group.cloudy += clear > 0.1 and cloud > 0.1 and light < clear
                condition = row["condition"]
                require(condition in {"cool_wet", "cool_dry", "warm_wet", "warm_dry"}, f"{where}: unknown condition")
                group.conditions.add(condition)
                group.peak_rain = max(group.peak_rain, rain)
                if summer or winter:
                    bucket = group.summer if summer else group.winter
                    bucket.samples += 1
                    bucket.temperature_sum += temperature
                    bucket.daylit_samples += clear > 0
                    bucket.warm_samples += condition.startswith("warm_")
        # springOut is signed net flow: a spring can absorb water. The three
        # remaining counters record cumulative transfers in one direction.
        for name, current, previous in zip(LEDGER[1:], this_ledger[1:], last_ledger[1:]):
            require(current >= previous, f"tick {tick}: decreasing {name}")
        if tick == 0:
            require(this_ledger == last_ledger, "expected an empty initial ledger")
        elif this_ledger[3] > last_ledger[3]:
            require(last_rain > 0, f"tick {tick}: rain credited during a dry interval")
            credited_years.add(1 + (tick - 1) // year)
        last_ledger, last_rain = this_ledger, max_rain
    require(next(samples, None) is None, "samples beyond the final tick")
    require(credited_years == {1, 2}, "both years must credit rain over finite water")
    require(last_ledger == tuple(summary["waterLedger"][key] for key in LEDGER), "final ledger disagrees with CSV")
    spring_out, sea_in, sea_out, rain_in = last_ledger
    expected_liters = summary["initialFiniteLiters"] + spring_out - sea_in + sea_out + rain_in
    require(expected_liters == summary["finalFiniteLiters"], "finite water balance failed")

    rows = []
    for (year_number, region), values in groups.items():
        where = f"year {year_number}, {region}"
        summer, winter = values.summer, values.winter
        warm_c, cold_c = summer.temperature_sum / summer.samples, winter.temperature_sum / winter.samples
        long_day, short_day = summer.daylit_samples / summer.samples, winter.daylit_samples / winter.samples
        require(summer.warm_samples / summer.samples > winter.warm_samples / winter.samples,
                f"{where}: rolling condition failed to recur")
        require(warm_c > cold_c and long_day > short_day, f"{where}: seasonal response")
        require(values.cloudy > 0 and values.peak_rain > 0 and len(values.conditions) > 1,
                f"{where}: missing regional weather variation")
        rows.append({"year": year_number, "region": region, "summerMeanC": round(warm_c, 2),
                     "winterMeanC": round(cold_c, 2), "summerDaylitFraction": round(long_day, 3),
                     "winterDaylitFraction": round(short_day, 3), "peakRainMmPerHour": values.peak_rain,
                     "seasonalConditions": sorted(values.conditions), "cloudAttenuatedSamples": values.cloudy})
    return {"samples": (ticks // period + 1) * len(REGIONS), "waterBalanceResidualLiters": 0, "regionsByYear": rows}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("csv", type=Path)
    parser.add_argument("summary", type=Path)
    args = parser.parse_args()
    with args.csv.open(newline="") as samples, args.summary.open() as report:
        result = verify(csv.DictReader(samples), json.load(report))
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    try:
        main()
    except (KeyError, ValueError, OSError) as error:
        sys.exit(f"weather gate: {error}")
