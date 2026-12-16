import type { Camera } from "./camera";
import { pointAt, type RoadGeometry } from "./geometry";
import type { Signal, Vehicle } from "./messages";

const ROAD_WIDTH = 7;
const VEHICLE_WIDTH = 2;
const MIN_ROAD_PIXELS = 1.5;
const MIN_VEHICLE_PIXELS = { length: 7, width: 3.5 };
const SIGNAL_RADIUS = 1.5;
const MIN_SIGNAL_PIXELS = 2.5;
const SIGNAL_COLORS = { green: "#16a34a", yellow: "#f59e0b", red: "#dc2626" };
const FULL_SPEED = 50 / 3.6;

// Draws the world in metres with the y axis pointing up.
export function drawScene(
  context: CanvasRenderingContext2D,
  camera: Camera,
  roads: Map<string, RoadGeometry>,
  vehicles: Vehicle[],
  signals: Signal[],
) {
  const { width, height } = context.canvas;
  context.resetTransform();
  context.clearRect(0, 0, width, height);

  const scale = camera.scale * devicePixelRatio;
  context.translate(width / 2, height / 2);
  context.scale(scale, -scale);
  context.translate(-camera.center.x, -camera.center.y);

  context.strokeStyle = "#b8c0cc";
  context.lineWidth = Math.max(ROAD_WIDTH, MIN_ROAD_PIXELS / camera.scale);
  context.lineCap = "round";
  context.lineJoin = "round";
  for (const { points } of roads.values()) {
    context.beginPath();
    for (const point of points) context.lineTo(point.x, point.y);
    context.stroke();
  }

  context.lineWidth = Math.max(VEHICLE_WIDTH, MIN_VEHICLE_PIXELS.width / camera.scale);
  context.lineCap = "butt";
  for (const vehicle of vehicles) {
    const road = roads.get(vehicle.roadId);
    if (!road) continue;
    const length = Math.max(vehicle.length, MIN_VEHICLE_PIXELS.length / camera.scale);
    const front = pointAt(road, vehicle.position);
    const rear = pointAt(road, vehicle.position - length);
    context.strokeStyle = speedColor(vehicle.speed);
    context.beginPath();
    context.moveTo(rear.x, rear.y);
    context.lineTo(front.x, front.y);
    context.stroke();
  }

  const radius = Math.max(SIGNAL_RADIUS, MIN_SIGNAL_PIXELS / camera.scale);
  for (const signal of signals) {
    const road = roads.get(signal.roadId);
    if (!road) continue;
    const { x, y } = pointAt(road, signal.position, ROAD_WIDTH / 2 + radius);
    context.fillStyle = SIGNAL_COLORS[signal.light];
    context.beginPath();
    context.arc(x, y, radius, 0, 2 * Math.PI);
    context.fill();
  }
}

// Maps speed from red (stopped) to green (full speed).
function speedColor(speed: number): string {
  const hue = 130 * Math.min(speed / FULL_SPEED, 1);
  return `hsl(${hue} 75% 40%)`;
}
