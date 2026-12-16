import { useState, type PointerEvent } from "react";
import { formatTime } from "./format";

const WIDTH = 460;
const HEIGHT = 150;
const PLOT = { left: 34, right: 450, top: 10, bottom: 126 };
const MIN_DURATION = 300;

type Value = { time: number; value: number };

type Props = {
  title: string;
  unit?: string;
  values: Value[];
  minTop: number;
};

export function LineChart({ title, unit = "", values, minTop }: Props) {
  const [hoveredTime, setHoveredTime] = useState<number | null>(null);

  const step = niceStep(Math.max(minTop, ...values.map(({ value }) => value)) / 2);
  const top = step * 2;
  const start = values[0]?.time ?? 0;
  const end = Math.max(values.at(-1)?.time ?? 0, start + MIN_DURATION);
  const x = (time: number) =>
    PLOT.left + ((time - start) / (end - start)) * (PLOT.right - PLOT.left);
  const y = (value: number) => PLOT.bottom - (value / top) * (PLOT.bottom - PLOT.top);

  const hovered = hoveredTime === null ? undefined : nearest(values, hoveredTime);
  const shown = hovered ?? values.at(-1);

  function hover(event: PointerEvent<SVGSVGElement>) {
    const bounds = event.currentTarget.getBoundingClientRect();
    const position = ((event.clientX - bounds.left) / bounds.width) * WIDTH;
    const progress = (position - PLOT.left) / (PLOT.right - PLOT.left);
    setHoveredTime(start + progress * (end - start));
  }

  return (
    <figure className="chart">
      <figcaption>
        {title}
        <span>
          {shown && (
            <>
              <strong>
                {Math.round(shown.value)} {unit}
              </strong>{" "}
              at {formatTime(shown.time)}
            </>
          )}
        </span>
      </figcaption>
      <svg
        viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
        role="img"
        aria-label={`${title} over time`}
        onPointerMove={hover}
        onPointerLeave={() => setHoveredTime(null)}
      >
        {[0, step, top].map((tick) => (
          <g key={tick}>
            <line className="grid" x1={PLOT.left} x2={PLOT.right} y1={y(tick)} y2={y(tick)} />
            <text x={PLOT.left - 6} y={y(tick) + 4} textAnchor="end">
              {tick}
            </text>
          </g>
        ))}
        <text x={PLOT.left} y={HEIGHT - 6}>
          {formatTime(start)}
        </text>
        <text x={PLOT.right} y={HEIGHT - 6} textAnchor="end">
          {formatTime(end)}
        </text>
        <polyline
          className="series"
          points={values.map(({ time, value }) => `${x(time)},${y(value)}`).join(" ")}
        />
        {hovered && (
          <line
            className="crosshair"
            x1={x(hovered.time)}
            x2={x(hovered.time)}
            y1={PLOT.top}
            y2={PLOT.bottom}
          />
        )}
        {shown && <circle className="marker" cx={x(shown.time)} cy={y(shown.value)} r={4} />}
      </svg>
    </figure>
  );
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
  return power * [1, 2, 5, 10].find((factor) => factor * power >= value)!;
}
