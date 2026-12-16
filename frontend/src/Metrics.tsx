import { formatTime, KMH } from "./format";
import { LineChart } from "./LineChart";
import type { Sample, Snapshot } from "./messages";

type Props = {
  snapshot: Snapshot | null;
  samples: Sample[];
};

export function Metrics({ snapshot, samples }: Props) {
  const metrics = snapshot?.metrics;
  const driving = snapshot?.vehicles.length ?? 0;

  return (
    <section className="metrics">
      <dl>
        <Tile
          label="Average speed"
          value={metrics && driving > 0 ? `${Math.round(metrics.averageSpeed * KMH)} km/h` : "–"}
        />
        <Tile
          label="Standing or crawling"
          value={metrics && driving > 0 ? `${metrics.stopped} of ${driving}` : "–"}
        />
        <Tile
          label="Delay per trip, last 5 min"
          value={metrics?.recentTrips ? `${formatTime(metrics.averageDelay)} min` : "–"}
        />
        <Tile label="Trips completed" value={String(snapshot?.arrived ?? 0)} />
        <Tile label="Waiting to enter" value={String(snapshot?.waiting ?? 0)} />
      </dl>
      <div className="charts">
        <LineChart
          title="Average speed"
          unit="km/h"
          minTop={40}
          values={samples.map((s) => ({ time: s.time, value: s.averageSpeed * KMH }))}
        />
        <LineChart
          title="Vehicles driving"
          minTop={20}
          values={samples.map((s) => ({ time: s.time, value: s.vehicles }))}
        />
      </div>
    </section>
  );
}

function Tile({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt>{label}</dt>
      <dd>{value}</dd>
    </div>
  );
}
