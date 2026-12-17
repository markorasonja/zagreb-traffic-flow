import { VEHICLE_SIZE } from "./renderer";

export type Incident = { id: number; x: number; y: number; crash: boolean; minutes: number };

type Walker = { x: number; y: number; angle: number; progress: number; width: number; seed: number };
type Light = { x: number; y: number; state: number };

const HEADER = 48;
const CAR_COLOURS = ["#e9ecef", "#2f353d", "#a7b0ba", "#5b6672", "#8f2f32", "#31537c", "#c9c2b4", "#47694f", "#d8dde2", "#1f242b"];
const KIND = { van: 1, truck: 2, bus: 3, tram: 4 };
const WIDTHS = [1.8, 2, 2.5, 2.55, 2.3];
const LIGHT_COLOURS: [number, number, number][] = [
  [0.9, 0.2, 0.18],
  [0.96, 0.72, 0.16],
  [0.18, 0.74, 0.4],
  [0.96, 0.72, 0.16],
];
const CLOTHES: [number, number, number][] = [
  [0.82, 0.36, 0.24],
  [0.2, 0.4, 0.62],
  [0.28, 0.3, 0.34],
  [0.78, 0.62, 0.25],
  [0.46, 0.3, 0.5],
];

function pack(colour: string): number {
  const value = parseInt(colour.slice(1), 16);
  return ((value & 255) << 16) | (value & 0xff00) | (value >> 16);
}

const carPaint = CAR_COLOURS.map(pack);
const vanPaint = [pack("#f1f1ee"), pack("#dfe3e6"), pack("#c8ccd0"), pack("#e3b23c")];
const truckPaint = [pack("#b8573a"), pack("#4c6a86"), pack("#d9d4c7"), pack("#5f7a58")];
const ZET_BLUE = pack("#1d6fd1");
const BROKEN = pack("#f08a24");
const CRASHED = pack("#e0322b");

/** Frame holds everything that moves, from the previous position to the next. */
export class Frame {
  readonly time: number;
  /** Previous and next position and angle, size and colour of every vehicle. */
  readonly vehicles: Float32Array<ArrayBuffer>;
  readonly incidents: Incident[] = [];
  private readonly index = new Map<number, number>();
  private readonly lights: Light[] = [];
  private readonly walkers: Walker[] = [];
  private readonly walkerStep: number;

  constructor(buffer: ArrayBuffer, previous: Frame | null, progress: number) {
    const data = new DataView(buffer);
    this.time = data.getFloat64(8, true);
    this.walkerStep = previous ? Math.max(0, this.time - previous.time) / 7 : 0;
    const [minX, minY, maxX, maxY] = [16, 20, 24, 28].map((at) => data.getFloat32(at, true));
    const x = (at: number) => minX + (data.getUint16(at, true) / 65535) * (maxX - minX);
    const y = (at: number) => minY + (data.getUint16(at, true) / 65535) * (maxY - minY);
    const [vehicles, lights, walkers, incidents] = [32, 36, 40, 44].map((at) => data.getUint32(at, true));

    this.vehicles = new Float32Array(vehicles * VEHICLE_SIZE);
    const paint = new Uint32Array(this.vehicles.buffer);
    let at = HEADER;
    for (let i = 0; i < vehicles; i++, at += 12) {
      const id = data.getUint32(at, true);
      const state = data.getUint8(at + 9);
      const kind = state & 7;
      const angle = (data.getUint8(at + 8) / 256) * 2 * Math.PI;
      const target = i * VEHICLE_SIZE;
      const v = this.vehicles;
      v[target + 2] = x(at + 4);
      v[target + 3] = y(at + 6);
      v[target + 5] = angle;
      const before = previous?.index.get(id);
      if (previous && before !== undefined) {
        // Motion continues from the place where the vehicle is drawn now.
        const p = previous.vehicles;
        const mix = (from: number) => p[before + from] + (p[before + from + (from < 4 ? 2 : 1)] - p[before + from]) * progress;
        v[target] = mix(0);
        v[target + 1] = mix(1);
        let turn = (p[before + 4] + (p[before + 5] - p[before + 4]) * progress - angle) % (2 * Math.PI);
        if (turn > Math.PI) turn -= 2 * Math.PI;
        if (turn < -Math.PI) turn += 2 * Math.PI;
        v[target + 4] = angle + turn;
        if (Math.hypot(v[target] - v[target + 2], v[target + 1] - v[target + 3]) > 400) {
          v.copyWithin(target, target + 2, target + 4);
        }
      } else {
        v[target] = v[target + 2];
        v[target + 1] = v[target + 3];
        v[target + 4] = angle;
      }
      v[target + 6] = data.getUint8(at + 10) / 4;
      v[target + 7] = WIDTHS[kind];
      const trouble = (state >> 4) & 3;
      let colour = carPaint[(id * 7) % carPaint.length];
      if (kind === KIND.van) colour = vanPaint[id % vanPaint.length];
      if (kind === KIND.truck) colour = truckPaint[id % truckPaint.length];
      if (kind >= KIND.bus) colour = ZET_BLUE;
      if (trouble) colour = trouble === 1 ? BROKEN : CRASHED;
      const lamps = (state & 8 ? 1 : 0) | (kind >= KIND.truck ? 4 : 0);
      paint[target + 8] = (colour | (lamps << 24)) >>> 0;
      this.index.set(id, target);
    }
    for (let i = 0; i < lights; i++, at += 6) {
      this.lights.push({ x: x(at), y: y(at + 2), state: data.getUint8(at + 4) });
    }
    for (let i = 0; i < walkers; i++, at += 8) {
      this.walkers.push({
        x: x(at),
        y: y(at + 2),
        angle: (data.getUint8(at + 4) / 256) * 2 * Math.PI,
        progress: data.getUint8(at + 5) / 255,
        width: data.getUint8(at + 6) / 4,
        seed: data.getUint8(at + 7),
      });
    }
    for (let i = 0; i < incidents; i++, at += 12) {
      this.incidents.push({
        id: data.getUint32(at, true),
        x: data.getInt16(at + 4, true) / 2,
        y: data.getInt16(at + 6, true) / 2,
        crash: data.getUint16(at + 8, true) === 1,
        minutes: data.getUint16(at + 10, true),
      });
    }
  }

  get count() {
    return this.vehicles.length / VEHICLE_SIZE;
  }

  /** dots returns circles for traffic lights and people. */
  dots(progress: number, scale: number, night: number): Float32Array {
    const result: number[] = [];
    if (scale < 0.9) return new Float32Array(0);
    const flash = Math.floor(performance.now() / 600) % 2 === 0;
    for (const { x, y, state } of this.lights) {
      if (state === 3 && flash) continue;
      const [r, g, b] = LIGHT_COLOURS[state];
      if (night > 0.3) result.push(x, y, 3.4, r, g, b, 0.22 * night);
      result.push(x, y, 1.35, 0.1, 0.11, 0.13, 1, x, y, 0.95, r, g, b, 1);
    }
    for (const walker of this.walkers) {
      const group = 1 + (walker.seed % 3);
      for (let i = 0; i < group; i++) {
        const away = (walker.seed + i) % 2 === 0;
        const t = Math.min(1, Math.max(0, walker.progress - this.walkerStep * (1 - progress) - i * 0.06));
        const across = (away ? t : 1 - t) * (walker.width + 3) - walker.width / 2 - 1.5;
        const along = (i - (group - 1) / 2) * 1.1;
        const [dx, dy] = [Math.cos(walker.angle), Math.sin(walker.angle)];
        const px = walker.x + dx * along + dy * across;
        const py = walker.y + dy * along - dx * across;
        const [r, g, b] = CLOTHES[(walker.seed + i * 2) % CLOTHES.length];
        result.push(px, py, 0.42, r, g, b, 1, px, py, 0.2, 0.93, 0.78, 0.65, 1);
      }
    }
    return new Float32Array(result);
  }
}
