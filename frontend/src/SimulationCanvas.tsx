import { useEffect, useRef, type PointerEvent, type RefObject } from "react";
import { fitCamera, pan, zoomAt, type Camera } from "./camera";
import { drawScene } from "./draw";
import { buildGeometry } from "./geometry";
import { interpolateVehicles, type Timeline } from "./interpolation";
import type { Network } from "./messages";

const ZOOM_SPEED = 0.002;

type Props = {
  network: Network | null;
  timeline: RefObject<Timeline | null>;
};

export function SimulationCanvas({ network, timeline }: Props) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  // The whole network is shown until the user moves the map.
  const fitted = useRef<Camera | null>(null);
  const moved = useRef<Camera | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current!;
    const context = canvas.getContext("2d")!;
    const roads = buildGeometry(network?.roads ?? []);
    let frame = 0;
    fitted.current = null;
    moved.current = null;

    function render() {
      const size = { width: canvas.clientWidth, height: canvas.clientHeight };
      const width = Math.round(size.width * devicePixelRatio);
      const height = Math.round(size.height * devicePixelRatio);
      if (canvas.width !== width || canvas.height !== height) {
        canvas.width = width;
        canvas.height = height;
        fitted.current = null;
      }
      fitted.current ??= fitCamera(roads.values(), size);
      const camera = moved.current ?? fitted.current;
      if (camera) {
        const vehicles = timeline.current
          ? interpolateVehicles(timeline.current, roads, performance.now())
          : [];
        drawScene(context, camera, roads, vehicles, timeline.current?.current.signals ?? []);
      }
      frame = requestAnimationFrame(render);
    }

    function zoom(event: WheelEvent) {
      event.preventDefault();
      const camera = moved.current ?? fitted.current;
      if (!camera) return;
      const bounds = canvas.getBoundingClientRect();
      const point = { x: event.clientX - bounds.left, y: event.clientY - bounds.top };
      const factor = Math.exp(-event.deltaY * ZOOM_SPEED);
      moved.current = zoomAt(camera, point, bounds, factor);
    }

    frame = requestAnimationFrame(render);
    canvas.addEventListener("wheel", zoom, { passive: false });
    return () => {
      cancelAnimationFrame(frame);
      canvas.removeEventListener("wheel", zoom);
    };
  }, [network, timeline]);

  function drag(event: PointerEvent<HTMLCanvasElement>) {
    const camera = moved.current ?? fitted.current;
    if (event.buttons !== 1 || !camera) return;
    moved.current = pan(camera, event.movementX, event.movementY);
  }

  return (
    <div className="map">
      <canvas
        ref={canvasRef}
        onPointerDown={(event) => event.currentTarget.setPointerCapture(event.pointerId)}
        onPointerMove={drag}
      />
      <button onClick={() => (moved.current = null)}>Reset view</button>
    </div>
  );
}
