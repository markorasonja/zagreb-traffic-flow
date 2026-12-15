import type { Point, Road } from "./messages";

export type RoadGeometry = {
  points: Point[];
  distances: number[];
  length: number;
};

export function buildGeometry(roads: Road[]): Map<string, RoadGeometry> {
  return new Map(
    roads.map(({ id, points }) => {
      const distances = [0];
      for (let i = 1; i < points.length; i++) {
        const step = Math.hypot(points[i].x - points[i - 1].x, points[i].y - points[i - 1].y);
        distances.push(distances[i - 1] + step);
      }
      return [id, { points, distances, length: distances[distances.length - 1] }];
    }),
  );
}

// Returns the point at a distance along a looped road.
export function pointAt(road: RoadGeometry, distance: number): Point {
  const { points, distances, length } = road;
  const target = ((distance % length) + length) % length;

  let low = 0;
  let high = distances.length - 1;
  while (high - low > 1) {
    const middle = (low + high) >> 1;
    if (distances[middle] <= target) low = middle;
    else high = middle;
  }

  const ratio = (target - distances[low]) / (distances[high] - distances[low]);
  return {
    x: points[low].x + (points[high].x - points[low].x) * ratio,
    y: points[low].y + (points[high].y - points[low].y) * ratio,
  };
}
