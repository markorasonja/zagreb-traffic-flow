import type { City, Sample, StateMessage } from "../api";
import { formatNumber } from "../format";

const RECENT = 15;

type Props = {
  city: City;
  state: StateMessage;
  samples: Sample[];
  onToggle: (bridge: number) => void;
  onShow: (bridge: number) => void;
};

/** Bridges shows how busy every bridge is and closes them. */
export function Bridges({ city, state, samples, onToggle, onShow }: Props) {
  const recent = samples.slice(-RECENT);
  const hourly = city.bridges.map(
    (_, i) => (recent.reduce((sum, sample) => sum + sample.bridges[i], 0) * 60) / Math.max(recent.length, 1),
  );
  const most = Math.max(1, ...hourly);

  return (
    <>
      <p className="hint">Zatvori most i gledaj kako se promet preslaguje. Isti grad bez promjene vrti se usporedno.</p>
      <ul className="bridges">
        {city.bridges.map((bridge, i) => {
          const closed = state.closed.includes(i);
          return (
            <li key={bridge.name} className={closed ? "closed" : ""}>
              <button className="name" onClick={() => onShow(i)} title="Prikaži na karti">
                {bridge.name}
              </button>
              <span className="count">{closed ? "zatvoren" : `${formatNumber(hourly[i])}/h`}</span>
              <button className="toggle" onClick={() => onToggle(i)} aria-label={`${closed ? "Otvori" : "Zatvori"}: ${bridge.name}`}>
                {closed ? "Otvori" : "Zatvori"}
              </button>
              <span className="bar" style={{ width: `${(hourly[i] / most) * 100}%` }} />
            </li>
          );
        })}
      </ul>
    </>
  );
}
