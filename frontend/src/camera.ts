import type { RoadGeometry } from "./geometry";
import type { Point } from "./messages";

const PADDING = 10;
const MAX_SCALE = 30;

// The camera looks at a world point. Scale is in pixels per metre.
export type Camera = { center: Point; scale: number; minScale: number };

export type Size = { width: number; height: number };

export function fitCamera(roads: Iterable<RoadGeometry>, size: Size): Camera | null {
  let minX = Infinity;
  let maxX = -Infinity;
  let minY = Infinity;
  let maxY = -Infinity;
  for (const { points } of roads) {
    for (const { x, y } of points) {
      minX = Math.min(minX, x);
      maxX = Math.max(maxX, x);
      minY = Math.min(minY, y);
      maxY = Math.max(maxY, y);
    }
  }
  if (minX > maxX) return null;

  const scale = Math.min(
    size.width / (maxX - minX + 2 * PADDING),
    size.height / (maxY - minY + 2 * PADDING),
  );
  return {
    center: { x: (minX + maxX) / 2, y: (minY + maxY) / 2 },
    scale,
    minScale: scale / 2,
  };
}

export function pan(camera: Camera, dx: number, dy: number): Camera {
  const { center, scale } = camera;
  return { ...camera, center: { x: center.x - dx / scale, y: center.y + dy / scale } };
}

// Zooms while keeping the world point under the given screen point in place.
export function zoomAt(camera: Camera, screen: Point, size: Size, factor: number): Camera {
  const scale = Math.min(Math.max(camera.scale * factor, camera.minScale), MAX_SCALE);
  const dx = screen.x - size.width / 2;
  const dy = screen.y - size.height / 2;
  const shift = 1 / camera.scale - 1 / scale;
  return {
    ...camera,
    center: { x: camera.center.x + dx * shift, y: camera.center.y - dy * shift },
    scale,
  };
}
