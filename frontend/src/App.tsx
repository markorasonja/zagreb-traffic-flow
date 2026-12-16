import { Metrics } from "./Metrics";
import { SimulationCanvas } from "./SimulationCanvas";
import { useSimulation } from "./useSimulation";

export function App() {
  const { connected, network, snapshot, samples, timeline, send } = useSimulation();
  const running = snapshot?.running ?? false;

  return (
    <main>
      <h1>Zagreb Traffic Flow</h1>
      <div className="controls">
        <button disabled={!connected} onClick={() => send(running ? "pause" : "start")}>
          {running ? "Pause" : "Start"}
        </button>
        <button disabled={!connected} onClick={() => send("reset")}>
          Reset
        </button>
        <button disabled={!connected || !running} onClick={() => send("brake")}>
          Brake one vehicle
        </button>
        <span className="status">
          {connected && snapshot ? `${snapshot.time.toFixed(1)} s` : "Connecting…"}
        </span>
        <span className="legend">
          0 <span className="scale" /> 50 km/h
        </span>
      </div>
      <SimulationCanvas network={network} timeline={timeline} />
      <Metrics snapshot={snapshot} samples={samples} />
      <footer>
        Map data ©{" "}
        <a href="https://www.openstreetmap.org/copyright">OpenStreetMap contributors</a>
      </footer>
    </main>
  );
}
