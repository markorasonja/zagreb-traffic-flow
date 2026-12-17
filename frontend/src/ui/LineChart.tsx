import { useState, type PointerEvent } from "react";
import { formatClock, formatNumber } from "../format";

const WIDTH = 300;
const HEIGHT = 104;
const PLOT = { left: 30, right: 294, top: 8, bottom: 84 };
const MIN_DURATION = 900;

export type Value = { time: number; value: number };

type Props = {
  title: string;
  unit: string;
  values: Value[];
  /** The same traffic without the user's changes. */
  reference?: Value[];
  minTop: number;
};

export function LineChart({ title, unit, values, reference = [], minTop }: Props) {
  const [hoveredTime, setHoveredTime] = useState<number | null>(null);

  const highest = Math.max(minTop, ...[...values, ...reference].map(({ value }) => value));
  const step = niceStep(highest / 2);
  const top = step * 2;
  const start = values[0]?.time ?? 0;
  const end = Math.max(values.at(-1)?.time ?? 0, start + MIN_DURATION);
  const x = (time: number) => PLOT.left + ((time - start) / (end - start)) * (PLOT.right - PLOT.left);
  const y = (value: number) => PLOT.bottom - (Math.max(value, 0) / top) * (PLOT.bottom - PLOT.top);
  const path = (line: Value[]) => line.map(({ time, value }) => `${x(time).toFixed(1)},${y(value).toFixed(1)}`).join(" ");

  const hovered = hoveredTime === null ? undefined : nearest(values, hoveredTime);
  const shown = hovered ?? values.at(-1);
  const compared = shown && nearest(reference, shown.time);

  function hover(event: PointerEvent<SVGSVGElement>) {
    const bounds = event.currentTarget.getBoundingClientRect();
    const position = ((event.clientX - bounds.left) / bounds.width) * WIDTH;
    setHoveredTime(start + ((position - PLOT.left) / (PLOT.right - PLOT.left)) * (end - start));
  }

  return (
    <figure className="chart">
      <figcaption>
        {title}
        {shown && (
          <span>
            <strong>
              {formatNumber(shown.value)} {unit}
            </strong>
            {compared && <> · bez promjena {formatNumber(compared.value)}</>}
            {hovered && <> u {formatClock(hovered.time)}</>}
          </span>
        )}
      </figcaption>
      <svg
        viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
        role="img"
        aria-label={`${title} kroz vrijeme`}
        onPointerMove={hover}
        onPointerLeave={() => setHoveredTime(null)}
      >
        {[0, step, top].map((tick) => (
          <g key={tick}>
            <line className="grid" x1={PLOT.left} x2={PLOT.right} y1={y(tick)} y2={y(tick)} />
            <text x={PLOT.left - 5} y={y(tick) + 3.5} textAnchor="end">
              {formatTick(tick)}
            </text>
          </g>
        ))}
        <text x={PLOT.left} y={HEIGHT - 6}>
          {formatClock(start)}
        </text>
        <text x={PLOT.right} y={HEIGHT - 6} textAnchor="end">
          {formatClock(end)}
        </text>
        {reference.length > 1 && <polyline className="reference" points={path(reference)} />}
        <polyline className="series" points={path(values)} />
        {hovered && (
          <line className="crosshair" x1={x(hovered.time)} x2={x(hovered.time)} y1={PLOT.top} y2={PLOT.bottom} />
        )}
        {shown && <circle className="marker" cx={x(shown.time)} cy={y(shown.value)} r={4} />}
      </svg>
    </figure>
  );
}

function formatTick(value: number): string {
  return value >= 1000 ? `${(value / 1000).toLocaleString("hr-HR")}k` : value.toLocaleString("hr-HR");
}

function nearest(values: Value[], time: number): Value | undefined {
  let best = values[0];
  for (const value of values) {
    if (Math.abs(value.time - time) < Math.abs(best.time - time)) best = value;
  }
  return best;
}

// Rounds up to 1, 2 or 5 times a power of ten.
function niceStep(value: number): number {
  const power = 10 ** Math.floor(Math.log10(value));
  return power * [1, 2, 5, 10].find((factor) => factor * power >= value * 0.999)!;
}
