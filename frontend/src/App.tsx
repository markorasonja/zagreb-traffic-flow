import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { loadCity, type City, type Command } from "./api";
import { Connection } from "./connection";
import { formatNumber } from "./format";
import { Camera, type Point } from "./map/camera";
import { loadMap } from "./map/loadMap";
import { MapView } from "./map/MapView";
import type { MapData } from "./map/mapWorker";
import { nightAt } from "./map/theme";
import { Bridges } from "./ui/Bridges";
import { Comparison } from "./ui/Comparison";
import { Conditions } from "./ui/Conditions";
import { Experiment } from "./ui/Experiment";
import { Overview } from "./ui/Overview";
import { Playback } from "./ui/Playback";

const PLACES = [
  { name: "Cijeli grad", x: 0, y: -500, scale: 0.06 },
  { name: "Trg bana Jelačića", x: -217, y: 900, scale: 2.2 },
  { name: "Kvaternikov trg", x: 1380, y: 1090, scale: 2.2 },
  { name: "Rotor Remetinec", x: -2250, y: -3130, scale: 1.8 },
  { name: "Jankomir", x: -8050, y: -700, scale: 0.8 },
  { name: "Most slobode", x: -30, y: -1910, scale: 0.9 },
];

const TABS = [
  ["overview", "Promet"],
  ["bridges", "Mostovi"],
  ["conditions", "Uvjeti"],
  ["experiment", "Pokus"],
] as const;

type Tab = (typeof TABS)[number][0];
type Placing = "breakdown" | "crash" | null;

export function App() {
  const [connection] = useState(() => new Connection());
  const { connected, state, samples, twinSamples } = useSyncExternalStore(connection.subscribe, connection.current);
  const camera = useRef(new Camera());
  const [map, setMap] = useState<MapData | null>(null);
  const [city, setCity] = useState<City | null>(null);
  const [error, setError] = useState("");
  const [tab, setTab] = useState<Tab>("overview");
  const [panelOpen, setPanelOpen] = useState(() => window.innerWidth > 720);
  const [placing, setPlacing] = useState<Placing>(null);
  const [colours, setColours] = useState(true);

  useEffect(() => {
    connection.open();
    return () => connection.close();
  }, [connection]);

  useEffect(() => {
    loadMap().then(setMap, (reason) => setError(String(reason)));
  }, []);

  useEffect(() => {
    if (connected && !city) loadCity().then(setCity, (reason) => setError(String(reason)));
  }, [connected, city]);

  const send = useCallback((command: Command) => connection.send(command), [connection]);
  const dark = nightAt(state?.time ?? 8 * 3600) > 0.5;
  const closed = state?.closed ?? [];
  const toggle = (bridge: number) => {
    send({ type: "bridge", bridge, closed: !closed.includes(bridge) });
    setTab("bridges");
  };
  const place = (at: Point) => {
    send({ type: "incident", ...at, crash: placing === "crash" });
    setPlacing(null);
  };

  return (
    <div className={dark ? "app dark" : "app"}>
      {map ? (
        <MapView
          map={map}
          camera={camera}
          connection={connection}
          mode={state?.twin ? "difference" : colours ? "flow" : "plain"}
          weather={state?.settings.weather ?? "dry"}
          markers={(city?.bridges ?? []).map((bridge, i) => ({ ...bridge, closed: closed.includes(i) }))}
          placing={placing !== null}
          onMarker={toggle}
          onPlace={place}
        />
      ) : (
        <p className="loading">{error || "Crtam Zagreb…"}</p>
      )}

      <header>
        <h1>Zagreb Traffic Flow</h1>
        <p>
          {!connected
            ? "Povezujem se sa simulacijom…"
            : city
              ? `${formatNumber(city.people)} stanovnika, ${formatNumber(city.trips / 1000)} tisuća vožnji na dan`
              : ""}
        </p>
      </header>

      {state && city && (
        <aside className={panelOpen ? "panel" : "panel collapsed"}>
          <nav role="tablist">
            {TABS.map(([id, label]) => (
              <button
                key={id}
                role="tab"
                aria-selected={panelOpen && tab === id}
                onClick={() => {
                  setPanelOpen(!(panelOpen && tab === id));
                  setTab(id);
                }}
              >
                {label}
              </button>
            ))}
          </nav>
          {panelOpen && (
            <div className="content" role="tabpanel">
              {tab === "overview" && <Overview state={state} samples={samples} twinSamples={twinSamples} />}
              {tab === "bridges" && (
                <Bridges
                  city={city}
                  state={state}
                  samples={samples}
                  onToggle={toggle}
                  onShow={(i) => camera.current.flyTo(city.bridges[i].x, city.bridges[i].y, 1.1)}
                />
              )}
              {state.twin && (tab === "overview" || tab === "bridges") && (
                <Comparison state={state} twin={state.twin} onEnd={() => send({ type: "endComparison" })} />
              )}
              {tab === "conditions" && (
                <Conditions settings={state.settings} onChange={(settings) => send({ type: "settings", settings })} />
              )}
              {tab === "experiment" && <Experiment results={city.results} names={city.bridges.map(({ name }) => name)} />}
            </div>
          )}
        </aside>
      )}

      <div className="tools">
        {PLACES.map(({ name, x, y, scale }) => (
          <button key={name} onClick={() => camera.current.flyTo(x, y, scale)}>
            {name}
          </button>
        ))}
        <hr />
        <button aria-pressed={placing === "breakdown"} onClick={() => setPlacing(placing === "breakdown" ? null : "breakdown")}>
          Dodaj kvar
        </button>
        <button aria-pressed={placing === "crash"} onClick={() => setPlacing(placing === "crash" ? null : "crash")}>
          Dodaj nesreću
        </button>
        {placing && <span>Klikni na cestu</span>}
      </div>

      <Legend comparing={Boolean(state?.twin)} colours={colours} onToggle={() => setColours(!colours)} />
      <Playback state={state} send={send} />
      <footer>
        © <a href="https://www.openstreetmap.org/copyright">OpenStreetMap contributors</a>, ZET, Hrvatske ceste
      </footer>
    </div>
  );
}

type LegendProps = { comparing: boolean; colours: boolean; onToggle: () => void };

function Legend({ comparing, colours, onToggle }: LegendProps) {
  if (comparing) {
    return (
      <div className="legend">
        <span>brže</span>
        <i className="difference" />
        <span>sporije nego bez promjene</span>
      </div>
    );
  }
  return (
    <button className="legend" aria-pressed={colours} onClick={onToggle} title="Uključi ili isključi boje zastoja">
      <span>usporeno</span>
      <i className={colours ? "" : "off"} />
      <span>stoji</span>
    </button>
  );
}
