import type { Sample, StateMessage } from "../api";
import { formatMinutes, formatNumber } from "../format";
import { LineChart } from "./LineChart";

type Props = { state: StateMessage; samples: Sample[]; twinSamples: Sample[] };

/** Overview sums up the traffic right now. */
export function Overview({ state, samples, twinSamples }: Props) {
  const last = samples.at(-1);
  const recent = samples.slice(-10);
  const mean = (value: (sample: Sample) => number) =>
    recent.reduce((sum, sample) => sum + value(sample), 0) / Math.max(recent.length, 1);
  const series = (value: (sample: Sample) => number, from: Sample[]) =>
    from.map((sample) => ({ time: sample.time, value: value(sample) }));
  const reference = state.twin ? twinSamples : [];

  return (
    <>
      <dl className="tiles">
        <div>
          <dt>Vozila na cesti</dt>
          <dd>{formatNumber(last?.vehicles ?? 0)}</dd>
        </div>
        <div>
          <dt>Stoji u koloni</dt>
          <dd>{formatNumber(last?.stopped ?? 0)}</dd>
        </div>
        <div>
          <dt>Izgubljeno po vožnji</dt>
          <dd>{formatMinutes(mean(({ delay }) => delay))} min</dd>
        </div>
        <div>
          <dt>Kašnjenje ZET-a</dt>
          <dd>{state.settings.transit ? `${formatMinutes(Math.max(0, mean(({ late }) => late)))} min` : "ne vozi"}</dd>
        </div>
      </dl>
      <LineChart
        title="Prosječna brzina"
        unit="km/h"
        minTop={50}
        values={series(({ speed }) => speed, samples)}
        reference={series(({ speed }) => speed, reference)}
      />
      <LineChart
        title="Vozila na cesti"
        unit=""
        minTop={1000}
        values={series(({ vehicles }) => vehicles, samples)}
        reference={series(({ vehicles }) => vehicles, reference)}
      />
      <p className="hint">
        {state.trams} tramvaja i {state.buses} autobusa vozi po voznom redu. Danas {formatNumber(state.totals.breakdowns)}{" "}
        kvarova i {formatNumber(state.totals.crashes)} nesreća.
      </p>
    </>
  );
}
