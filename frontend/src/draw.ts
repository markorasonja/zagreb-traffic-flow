import type { Point, Road, Vehicle } from "./messages";

const ROAD_WIDTH = 7;
const VEHICLE_LENGTH = 4.5;
const VEHICLE_WIDTH = 2;
const PADDING = 10;

// Draws the world in metres, scaled to fit the canvas with the y axis pointing up.
export function drawScene(
  context: CanvasRenderingContext2D,
  roads: Road[],
  vehicles: Vehicle[],
) {
  const { width, height } = context.canvas;
  context.resetTransform();
  context.clearRect(0, 0, width, height);
  if (roads.length === 0) return;

  fitToRoads(context, roads);

  context.strokeStyle = "#9aa5b1";
  context.lineWidth = ROAD_WIDTH;
  for (const road of roads) {
    context.beginPath();
    context.moveTo(road.start.x, road.start.y);
    context.lineTo(road.end.x, road.end.y);
    context.stroke();
  }

  const roadsById = new Map(roads.map((road) => [road.id, road]));
  context.fillStyle = "#2563eb";
  for (const vehicle of vehicles) {
    const road = roadsById.get(vehicle.roadId);
    if (road) drawVehicle(context, road, vehicle.position);
  }
}

function fitToRoads(context: CanvasRenderingContext2D, roads: Road[]) {
  const { width, height } = context.canvas;
  const points: Point[] = roads.flatMap((road) => [road.start, road.end]);
  const xs = points.map((p) => p.x);
  const ys = points.map((p) => p.y);
  const minX = Math.min(...xs);
  const maxX = Math.max(...xs);
  const minY = Math.min(...ys);
  const maxY = Math.max(...ys);

  const scale = Math.min(
    width / (maxX - minX + 2 * PADDING),
    height / (maxY - minY + 2 * PADDING),
  );
  context.translate(width / 2, height / 2);
  context.scale(scale, -scale);
  context.translate(-(minX + maxX) / 2, -(minY + maxY) / 2);
}

function drawVehicle(context: CanvasRenderingContext2D, road: Road, position: number) {
  const angle = Math.atan2(road.end.y - road.start.y, road.end.x - road.start.x);
  context.save();
  context.translate(road.start.x, road.start.y);
  context.rotate(angle);
  context.fillRect(
    position - VEHICLE_LENGTH,
    -VEHICLE_WIDTH / 2,
    VEHICLE_LENGTH,
    VEHICLE_WIDTH,
  );
  context.restore();
}
