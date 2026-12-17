import { useState } from "react";
import type { Command, StateMessage } from "../api";
import { formatClock, formatNumber } from "../format";

const RATES = [1, 5, 15, 60, 120];

type Props = { state: StateMessage | null; send: (command: Command) => void };

/** Playback controls the speed of time and the time of day. */
export function Playback({ state, send }: Props) {
  const [hour, setHour] = useState<number | null>(null);
  if (!state) return null;
  const warming = state.time < state.readyAt;
  const now = warming ? state.readyAt : state.time;
  const limited = state.running && !warming && state.measured < state.rate * 0.85 && state.rate > 15;
  const jump = () => {
    if (hour !== null) send({ type: "restart", hour });
    setHour(null);
  };

  return (
    <section className="playback" aria-label="Vrijeme simulacije">
      <button
        className="play"
        onClick={() => send({ type: "run", running: !state.running })}
        aria-label={state.running ? "Zaustavi" : "Pokreni"}
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          {state.running ? <path d="M7 5h4v14H7zM13 5h4v14h-4z" /> : <path d="M8 5l12 7-12 7z" />}
        </svg>
      </button>
      <div className="clock">
        <strong>{formatClock(hour === null ? now : hour * 3600)}</strong>
        <small>
          {warming
            ? `puni se promet ${Math.round(((state.time - state.startedAt) / (state.readyAt - state.startedAt)) * 100)} %`
            : limited
              ? `računalo stiže ${formatNumber(state.measured)}×`
              : "radni dan"}
        </small>
      </div>
      <label className="day">
        <span className="hidden">Doba dana</span>
        <input
          type="range"
          min={0}
          max={23.75}
          step={0.25}
          value={hour ?? (now / 3600) % 24}
          onChange={(event) => setHour(Number(event.target.value))}
          onPointerUp={jump}
          onKeyUp={jump}
        />
        <span className="hours" aria-hidden="true">
          {[0, 6, 12, 18, 24].map((tick) => (
            <span key={tick}>{tick}</span>
          ))}
        </span>
      </label>
      <div className="segments" role="group" aria-label="Brzina simulacije">
        {RATES.map((rate) => (
          <button key={rate} aria-pressed={state.rate === rate} onClick={() => send({ type: "rate", rate })}>
            {rate}×
          </button>
        ))}
      </div>
    </section>
  );
}
