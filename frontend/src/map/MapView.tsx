import { useEffect, useRef, useState, type RefObject } from "react";
import type { Weather } from "../api";
import type { Connection } from "../connection";
import { Camera, type Point } from "./camera";
import type { Incident } from "./frames";
import { drawLabels, sortLabels } from "./labels";
import type { MapData } from "./mapWorker";
import { Renderer, type Mode } from "./renderer";
import { nightAt, themeAt } from "./theme";
import { WeatherLayer } from "./WeatherLayer";

const DETAIL_SCALE = 0.9;
const VIEW_INTERVAL = 120;

export type Marker = { name: string; x: number; y: number; closed: boolean };

type Props = {
  map: MapData;
  camera: RefObject<Camera>;
  connection: Connection;
  mode: Mode;
  weather: Weather;
  markers: Marker[];
  placing: boolean;
  onMarker: (index: number) => void;
  onPlace: (at: Point) => void;
};

/** MapView draws the city and lets the user move around it. */
export function MapView({ map, camera, connection, mode, weather, markers, placing, onMarker, onPlace }: Props) {
  const container = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const names = useRef<HTMLCanvasElement>(null);
  const layer = useRef<HTMLDivElement>(null);
  const modeRef = useRef(mode);
  modeRef.current = mode;
  const weatherRef = useRef(weather);
  weatherRef.current = weather;
  const [incidents, setIncidents] = useState<Incident[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    const view = camera.current;
    const context = names.current!.getContext("2d")!;
    let renderer: Renderer;
    try {
      renderer = new Renderer(canvas.current!, map);
    } catch (reason) {
      setError(String(reason));
      return;
    }
    const labels = sortLabels(map.labels);
    let ratio = 1;
    let request = 0;
    let drawn = "";
    let placed = "";
    let sent = "";
    let sentAt = 0;
    let flowVersion = -1;
    let incidentKey = "";

    const resize = () => {
      const { clientWidth: width, clientHeight: height } = container.current!;
      ratio = Math.min(window.devicePixelRatio, 2);
      for (const element of [canvas.current!, names.current!]) {
        element.width = width * ratio;
        element.height = height * ratio;
      }
      view.resize({ width, height });
      drawn = "";
    };
    const observer = new ResizeObserver(resize);
    observer.observe(container.current!);
    resize();

    const render = (now: number) => {
      request = requestAnimationFrame(render);
      view.animate(now);
      const { frame, flow } = connection;
      const time = frame?.time ?? connection.current().state?.time ?? 8 * 3600;
      const theme = themeAt(nightAt(time), weatherRef.current === "snow");
      if (flow && flow.version !== flowVersion) {
        renderer.setStates(flow.now, flow.before);
        flowVersion = flow.version;
      }
      renderer.draw(view, theme, modeRef.current, frame, connection.progress(now), ratio);

      const position = `${view.x},${view.y},${view.scale}`;
      const key = `${position},${theme.night.toFixed(2)},${view.size.width},${view.size.height}`;
      if (key !== drawn) {
        drawLabels(context, labels, view, theme, ratio);
        drawn = key;
      }
      const nextIncidents = frame?.incidents ?? [];
      const nextKey = nextIncidents.map(({ id, minutes }) => `${id}:${minutes}`).join();
      if (nextKey !== incidentKey) {
        incidentKey = nextKey;
        setIncidents(nextIncidents);
        placed = "";
      }
      const markerKey = `${key},${layer.current!.childElementCount}`;
      if (markerKey !== placed) {
        for (const element of layer.current!.children as HTMLCollectionOf<HTMLElement>) {
          const { x, y } = view.toScreen(Number(element.dataset.x), Number(element.dataset.y));
          element.style.transform = `translate(${x}px, ${y}px)`;
        }
        placed = markerKey;
      }
      if (key !== sent && now - sentAt > VIEW_INTERVAL) {
        connection.send({ type: "view", view: { ...view.bounds(0.12), detail: view.scale > DETAIL_SCALE } });
        sent = key;
        sentAt = now;
      }
    };
    request = requestAnimationFrame(render);
    return () => {
      cancelAnimationFrame(request);
      observer.disconnect();
    };
  }, [map, camera, connection]);

  useEffect(() => {
    const element = container.current!;
    const pointers = new Map<number, Point>();
    let moved = 0;
    const at = (event: MouseEvent): Point => {
      const bounds = element.getBoundingClientRect();
      return { x: event.clientX - bounds.left, y: event.clientY - bounds.top };
    };
    const down = (event: PointerEvent) => {
      if ((event.target as HTMLElement).closest("button")) return;
      element.setPointerCapture(event.pointerId);
      pointers.set(event.pointerId, at(event));
      moved = 0;
    };
    const move = (event: PointerEvent) => {
      const before = pointers.get(event.pointerId);
      if (!before) return;
      const next = at(event);
      const others = [...pointers].filter(([id]) => id !== event.pointerId).map(([, point]) => point);
      pointers.set(event.pointerId, next);
      moved += Math.hypot(next.x - before.x, next.y - before.y);
      const share = others.length ? 0.5 : 1;
      camera.current.pan((next.x - before.x) * share, (next.y - before.y) * share);
      if (others.length) {
        const distance = (point: Point) => Math.hypot(point.x - others[0].x, point.y - others[0].y);
        const middle = { x: (next.x + others[0].x) / 2, y: (next.y + others[0].y) / 2 };
        camera.current.zoom(distance(next) / Math.max(distance(before), 1), middle);
      }
    };
    const up = (event: PointerEvent) => {
      if (!pointers.delete(event.pointerId) || event.type === "pointercancel") return;
      if (moved < 5 && pointers.size === 0) {
        const { x, y } = at(event);
        place.current?.(camera.current.toMap(x, y));
      }
    };
    const wheel = (event: WheelEvent) => {
      event.preventDefault();
      const lines = event.deltaMode === 1 ? 16 : 1;
      const speed = event.ctrlKey ? 0.01 : 0.0018;
      camera.current.zoom(Math.exp(-event.deltaY * lines * speed), at(event));
    };
    const double = (event: MouseEvent) => {
      if (!(event.target as HTMLElement).closest("button")) camera.current.zoom(2, at(event));
    };
    const key = (event: KeyboardEvent) => {
      const step = 90;
      const { width, height } = camera.current.size;
      const actions: Record<string, () => void> = {
        ArrowLeft: () => camera.current.pan(step, 0),
        ArrowRight: () => camera.current.pan(-step, 0),
        ArrowUp: () => camera.current.pan(0, step),
        ArrowDown: () => camera.current.pan(0, -step),
        "+": () => camera.current.zoom(1.4, { x: width / 2, y: height / 2 }),
        "-": () => camera.current.zoom(1 / 1.4, { x: width / 2, y: height / 2 }),
      };
      if (event.target === element && actions[event.key]) {
        event.preventDefault();
        actions[event.key]();
      }
    };
    element.addEventListener("pointerdown", down);
    element.addEventListener("pointermove", move);
    element.addEventListener("pointerup", up);
    element.addEventListener("pointercancel", up);
    element.addEventListener("wheel", wheel, { passive: false });
    element.addEventListener("dblclick", double);
    element.addEventListener("keydown", key);
    return () => {
      element.removeEventListener("pointerdown", down);
      element.removeEventListener("pointermove", move);
      element.removeEventListener("pointerup", up);
      element.removeEventListener("pointercancel", up);
      element.removeEventListener("wheel", wheel);
      element.removeEventListener("dblclick", double);
      element.removeEventListener("keydown", key);
    };
  }, [camera]);

  const place = useRef<((at: Point) => void) | null>(null);
  place.current = placing ? onPlace : null;

  return (
    <div ref={container} className={placing ? "map placing" : "map"} tabIndex={0} aria-label="Karta Zagreba">
      <canvas ref={canvas} />
      <canvas ref={names} />
      <WeatherLayer weather={weather} />
      {error && <p className="map-error">{error}</p>}
      <div ref={layer} className="markers">
        {markers.map((marker, index) => (
          <div key={marker.name} data-x={marker.x} data-y={marker.y}>
            <button
              className={marker.closed ? "bridge closed" : "bridge"}
              onClick={() => onMarker(index)}
              title={marker.closed ? "Otvori most" : "Zatvori most"}
            >
              <span aria-hidden="true">{marker.closed ? "✕" : ""}</span>
              {marker.name}
            </button>
          </div>
        ))}
        {incidents.map((incident) => (
          <div key={incident.id} data-x={incident.x} data-y={incident.y}>
            <span
              className={incident.crash ? "incident crash" : "incident"}
              title={`${incident.crash ? "Nesreća" : "Kvar"}, još ${incident.minutes} min`}
            >
              {incident.crash ? "✶" : "!"}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
