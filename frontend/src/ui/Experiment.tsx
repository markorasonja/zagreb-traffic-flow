import type { City } from "../api";
import { formatNumber, formatSigned } from "../format";

/** Experiment shows how much every bridge matters under many random assumptions. */
export function Experiment({ results, names }: { results: City["results"]; names: string[] }) {
  if (!results) return <p className="hint">Rezultati pokusa još nisu izračunati.</p>;
  const { bridges, variants, minutes, noise } = results;
  const highest = Math.max(...bridges.map(({ high }) => high), 1);
  const lowest = Math.min(...bridges.map(({ low }) => low), 0);
  const at = (value: number) => ((value - lowest) / (highest - lowest)) * 100;
  const [first, second] = bridges;

  const inCity = names.map((_, i) => i).filter((i) => !names[i].startsWith("Obilaznica"));
  const wins = new Map<string, number>();
  for (const { extra } of variants) {
    const worst = names[inCity.reduce((a, b) => (extra[b] > extra[a] ? b : a))];
    wins.set(worst, (wins.get(worst) ?? 0) + 1);
  }
  const cityRanking = [...wins].sort((a, b) => b[1] - a[1]);

  return (
    <>
      <h3>Bez kojeg mosta Zagreb najteže funkcionira?</h3>
      <p>
        <strong>{first.name}</strong> je najvažniji u {formatNumber(first.worst * 100)} % od {variants.length} varijanti.
        {second && second.worst > 0.15 && <> Blizu je {second.name} s {formatNumber(second.worst * 100)} %.</>}
      </p>
      <p>
        Gledaju li se samo mostovi u gradu, najvažniji su, prema broju varijanti:{" "}
        {cityRanking.map(([name, count]) => `${name} (${count})`).join(", ")}.
        {cityRanking.length > 1 && cityRanking[0][1] < variants.length * 0.75 && (
          <> Poredak ovisi o pretpostavkama, pa tu nema jasnog odgovora.</>
        )}
      </p>
      <ul className="ranking">
        {bridges.map((bridge) => (
          <li
            key={bridge.name}
            title={`Najgori u ${formatNumber(bridge.worst * 100)} % varijanti, ${formatNumber(bridge.vehicles)} vozila/h`}
          >
            <span>{bridge.name}</span>
            <strong>{formatSigned(bridge.median)} h</strong>
            <span className="range">
              <i style={{ left: `${at(0)}%` }} className="zero" />
              <i style={{ left: `${at(bridge.low)}%`, width: `${at(bridge.high) - at(bridge.low)}%` }} className="span" />
              <i style={{ left: `${at(bridge.median)}%` }} className="dot" />
            </span>
          </li>
        ))}
      </ul>
      <p className="hint">
        Dodatni sati svih vozila nakon {minutes} min bez mosta. Točka je srednja varijanta, a crta obuhvaća 80 %
        varijanti. Svaka nasumično bira doba dana, vrijeme, količinu prometa, pješake, kvarove, semafore i
        ponašanje vozača. Razlike do oko {formatNumber(noise)} h obično su slučajne, jer se toliko razlikuju i dva
        ista dana sa svim mostovima otvorenima.
      </p>
    </>
  );
}
