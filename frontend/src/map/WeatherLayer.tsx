import { useEffect, useRef } from "react";
import type { Weather } from "../api";

type Drop = { x: number; y: number; depth: number };

/** WeatherLayer draws rain, snow or fog over the map. */
export function WeatherLayer({ weather }: { weather: Weather }) {
  const canvas = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    if (weather !== "rain" && weather !== "snow") return;
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const element = canvas.current!;
    const context = element.getContext("2d")!;
    const rain = weather === "rain";
    const drops: Drop[] = Array.from({ length: rain ? 220 : 260 }, () => ({
      x: Math.random(),
      y: Math.random(),
      depth: 0.4 + Math.random() * 0.6,
    }));
    let last = performance.now();
    let request = 0;
    const draw = (now: number) => {
      request = requestAnimationFrame(draw);
      const passed = Math.min(now - last, 50) / 1000;
      last = now;
      const { clientWidth: width, clientHeight: height } = element;
      if (element.width !== width || element.height !== height) Object.assign(element, { width, height });
      context.clearRect(0, 0, width, height);
      context.beginPath();
      for (const drop of drops) {
        drop.y += passed * drop.depth * (rain ? 1.5 : 0.09);
        drop.x += passed * (rain ? -0.12 : Math.sin(now / 1400 + drop.depth * 20) * 0.02);
        if (drop.y > 1) Object.assign(drop, { y: 0, x: Math.random() * 1.1 });
        const [x, y] = [drop.x * width, drop.y * height];
        context.moveTo(x, y);
        if (rain) context.lineTo(x + 2.4 * drop.depth, y - 20 * drop.depth);
        else context.arc(x, y, 2.2 * drop.depth, 0, 2 * Math.PI);
      }
      if (rain) {
        context.strokeStyle = "rgba(120, 150, 185, 0.42)";
        context.stroke();
      } else {
        context.fillStyle = "rgba(255, 255, 255, 0.85)";
        context.fill();
      }
    };
    request = requestAnimationFrame(draw);
    return () => {
      cancelAnimationFrame(request);
      context.clearRect(0, 0, element.width, element.height);
    };
  }, [weather]);

  return <canvas ref={canvas} className={`weather ${weather}`} />;
}
