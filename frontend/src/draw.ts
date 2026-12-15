import { pointAt, type RoadGeometry } from "./geometry";
import type { Vehicle } from "./messages";

const ROAD_WIDTH = 5;
const VEHICLE_WIDTH = 2;
const PADDING = 10;
const FULL_SPEED = 50 / 3.6;

// Draws the world in metres, scaled to fit the canvas with the y axis pointing up.
export function drawScene(
  context: CanvasRenderingContext2D,
  roads: Map<string, RoadGeometry>,
  vehicles: Vehicle[],
) {
  const { width, height } = context.canvas;
  context.resetTransform();
  context.clearRect(0, 0, width, height);
  if (roads.size === 0) return;

  fitToRoads(context, roads);

  context.strokeStyle = "#d2d6dc";
  context.lineWidth = ROAD_WIDTH;
  context.lineJoin = "round";
  for (const { points } of roads.values()) {
    context.beginPath();
    for (const point of points) context.lineTo(point.x, point.y);
    context.stroke();
  }

  context.lineWidth = VEHICLE_WIDTH;
  for (const vehicle of vehicles) {
    const road = roads.get(vehicle.roadId);
    if (!road) continue;
    const front = pointAt(road, vehicle.position);
    const rear = pointAt(road, vehicle.position - vehicle.length);
    context.strokeStyle = speedColor(vehicle.speed);
    context.beginPath();
    context.moveTo(rear.x, rear.y);
    context.lineTo(front.x, front.y);
    context.stroke();
  }
}

function fitToRoads(context: CanvasRenderingContext2D, roads: Map<string, RoadGeometry>) {
  const { width, height } = context.canvas;
  let minX = Infinity;
  let maxX = -Infinity;
  let minY = Infinity;
  let maxY = -Infinity;
  for (const { points } of roads.values()) {
    for (const { x, y } of points) {
      minX = Math.min(minX, x);
      maxX = Math.max(maxX, x);
      minY = Math.min(minY, y);
      maxY = Math.max(maxY, y);
    }
  }

  const scale = Math.min(
    width / (maxX - minX + 2 * PADDING),
    height / (maxY - minY + 2 * PADDING),
  );
  context.translate(width / 2, height / 2);
  context.scale(scale, -scale);
  context.translate(-(minX + maxX) / 2, -(minY + maxY) / 2);
}

// Maps speed from red (stopped) to green (full speed).
function speedColor(speed: number): string {
  const hue = 130 * Math.min(speed / FULL_SPEED, 1);
  return `hsl(${hue} 75% 40%)`;
}
