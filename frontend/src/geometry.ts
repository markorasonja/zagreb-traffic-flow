import type { Point, Road } from "./messages";

const TWO_WAY_OFFSET = 1.75;

export type RoadGeometry = {
  points: Point[];
  distances: number[];
  length: number;
  loop: boolean;
  // Distance vehicles are drawn to the right of the road line.
  offset: number;
};

export function buildGeometry(roads: Road[]): Map<string, RoadGeometry> {
  const keys = new Set(roads.map((road) => directionKey(road.points)));

  return new Map(
    roads.map(({ id, points }) => {
      const distances = [0];
      for (let i = 1; i < points.length; i++) {
        const step = Math.hypot(points[i].x - points[i - 1].x, points[i].y - points[i - 1].y);
        distances.push(distances[i - 1] + step);
      }
      const start = points[0];
      const end = points[points.length - 1];
      const loop = start.x === end.x && start.y === end.y;
      const twoWay = !loop && keys.has(directionKey(points.toReversed()));
      return [
        id,
        {
          points,
          distances,
          length: distances[distances.length - 1],
          loop,
          offset: twoWay ? TWO_WAY_OFFSET : 0,
        },
      ];
    }),
  );
}

function directionKey(points: Point[]): string {
  return points.map(({ x, y }) => `${x},${y}`).join(" ");
}

// Returns the point where a vehicle is drawn at a distance along a road.
// Distances before the start continue backwards, or around the loop.
// The side distance moves the point further to the right.
export function pointAt(road: RoadGeometry, distance: number, side = 0): Point {
  const { points, distances, length, loop } = road;
  const offset = road.offset + side;
  const target = loop ? ((distance % length) + length) % length : distance;

  let low = 0;
  let high = distances.length - 1;
  while (high - low > 1) {
    const middle = (low + high) >> 1;
    if (distances[middle] <= target) low = middle;
    else high = middle;
  }

  const step = distances[high] - distances[low];
  const directionX = (points[high].x - points[low].x) / step;
  const directionY = (points[high].y - points[low].y) / step;
  const along = target - distances[low];
  return {
    x: points[low].x + directionX * along + directionY * offset,
    y: points[low].y + directionY * along - directionX * offset,
  };
}
