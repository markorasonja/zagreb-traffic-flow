import type { RoadGeometry } from "./geometry";
import type { Snapshot, Vehicle } from "./messages";

const SNAPSHOT_INTERVAL_MS = 100;

export type Timeline = {
  previous: Snapshot;
  current: Snapshot;
  receivedAt: number;
};

export function addSnapshot(
  timeline: Timeline | null,
  snapshot: Snapshot,
  now: number,
): Timeline {
  if (!timeline || snapshot.time < timeline.current.time) {
    return { previous: snapshot, current: snapshot, receivedAt: now };
  }
  if (snapshot.time === timeline.current.time) {
    return { ...timeline, current: snapshot };
  }
  return { previous: timeline.current, current: snapshot, receivedAt: now };
}

// Returns vehicles between the last two snapshots.
// A vehicle on another road, or behind its last position on a loop, has passed a road end.
export function interpolateVehicles(
  timeline: Timeline,
  roads: Map<string, RoadGeometry>,
  now: number,
): Vehicle[] {
  const progress = Math.min((now - timeline.receivedAt) / SNAPSHOT_INTERVAL_MS, 1);
  const previous = new Map(timeline.previous.vehicles.map((v) => [v.id, v]));

  return timeline.current.vehicles.map((vehicle) => {
    const from = previous.get(vehicle.id);
    const road = from && roads.get(from.roadId);
    if (!from || !road) return vehicle;

    if (from.roadId === vehicle.roadId && from.position <= vehicle.position) {
      const distance = vehicle.position - from.position;
      return { ...vehicle, position: from.position + distance * progress };
    }

    const remaining = road.length - from.position;
    const travelled = (remaining + vehicle.position) * progress;
    return travelled < remaining
      ? { ...vehicle, roadId: from.roadId, position: from.position + travelled }
      : { ...vehicle, position: travelled - remaining };
  });
}
