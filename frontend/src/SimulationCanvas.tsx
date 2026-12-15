import { useEffect, useRef, type RefObject } from "react";
import { drawScene } from "./draw";
import { buildGeometry } from "./geometry";
import { interpolateVehicles, type Timeline } from "./interpolation";
import type { Network } from "./messages";

type Props = {
  network: Network | null;
  timeline: RefObject<Timeline | null>;
};

export function SimulationCanvas({ network, timeline }: Props) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current!;
    const context = canvas.getContext("2d")!;
    const roads = buildGeometry(network?.roads ?? []);
    let frame = 0;

    function render() {
      const width = Math.round(canvas.clientWidth * devicePixelRatio);
      const height = Math.round(canvas.clientHeight * devicePixelRatio);
      if (canvas.width !== width || canvas.height !== height) {
        canvas.width = width;
        canvas.height = height;
      }
      const vehicles = timeline.current
        ? interpolateVehicles(timeline.current, roads, performance.now())
        : [];
      drawScene(context, roads, vehicles);
      frame = requestAnimationFrame(render);
    }

    frame = requestAnimationFrame(render);
    return () => cancelAnimationFrame(frame);
  }, [network, timeline]);

  return <canvas ref={canvasRef} />;
}
