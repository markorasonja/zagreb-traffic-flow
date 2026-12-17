import earcut from "earcut";

export type Label = { name: string; kind: string; x: number; y: number; angle?: number };

/** Geometry that is ready for the graphics card. Positions are in metres. */
export type MapData = {
  labels: Label[];
  edgeCount: number;
  /** Triangles with x, y and the area kind. */
  areas: Float32Array;
  buildings: { positions: Float32Array; indices: Uint32Array };
  roads: Float32Array;
  junctions: Float32Array;
  rails: Float32Array;
};

/** Numbers of one line segment in `roads`, `junctions` and `rails`. */
export const SEGMENT_SIZE = 9;

type Layer = { name: string; parts: Uint16Array; points: Int16Array };
type Header = {
  unit: number;
  edges: number;
  labels: Label[];
  layers: { name: string; parts: number; points: number }[];
};

const AREAS = ["homes", "work", "grass", "park", "forest", "water"];
const HOLE = 1 << 15;

self.onmessage = async ({ data: url }: MessageEvent<string>) => {
  try {
    const response = await fetch(url);
    if (!response.ok) throw new Error(`The map could not be loaded (${response.status})`);
    const { data, buffers } = prepare(await response.arrayBuffer());
    self.postMessage({ data }, { transfer: buffers });
  } catch (error) {
    self.postMessage({ error: String(error) });
  }
};

function prepare(buffer: ArrayBuffer): { data: MapData; buffers: ArrayBuffer[] } {
  const headerSize = new DataView(buffer).getUint32(0, true);
  const header: Header = JSON.parse(new TextDecoder().decode(new Uint8Array(buffer, 4, headerSize)));
  let offset = 4 + headerSize;
  const classes = new Uint8Array(buffer, offset, header.edges * 4);
  offset += header.edges * 4;
  const layers = new Map<string, Layer>();
  for (const { name, parts, points } of header.layers) {
    const sizes = new Uint16Array(buffer, offset, parts);
    offset += (parts + (parts % 2)) * 2;
    layers.set(name, { name, parts: sizes, points: new Int16Array(buffer, offset, points * 2) });
    offset += points * 4;
  }
  const layer = (name: string) => layers.get(name)!;

  const areas: number[] = [];
  AREAS.forEach((name, kind) => {
    eachPolygon(layer(name), (ring, holes) => {
      const flat = Array.from(ring, (v) => v * header.unit);
      for (const i of earcut(flat, holes)) areas.push(flat[i * 2], flat[i * 2 + 1], kind);
    });
  });

  const outlines = layer("buildings");
  const positions = new Float32Array(outlines.points.length);
  for (let i = 0; i < positions.length; i++) positions[i] = outlines.points[i] * header.unit;
  const indices: number[] = [];
  let first = 0;
  for (const size of outlines.parts) {
    const ring = positions.subarray(first * 2, (first + size) * 2);
    for (const i of earcut(ring)) indices.push(first + i);
    first += size;
  }

  // Less important roads are drawn first.
  const roads: number[][] = Array.from({ length: 8 }, () => []);
  eachLine(layer("roads"), header.unit, (line, edge) => {
    const [kind, lanes, twoWay] = classes.subarray(edge * 4);
    addSegments(roads[kind], line, edge, kind, lanes, twoWay);
  });
  const junctions: number[] = [];
  eachLine(layer("moves"), header.unit, (line) => addSegments(junctions, line, 0, 1, 1, 0));
  const rails: number[] = [];
  eachLine(layer("train"), header.unit, (line) => addSegments(rails, line, 0, 9, 1, 0));
  eachLine(layer("tram"), header.unit, (line) => addSegments(rails, line, 0, 8, 1, 0));

  const data: MapData = {
    labels: header.labels,
    edgeCount: header.edges,
    areas: new Float32Array(areas),
    buildings: { positions, indices: new Uint32Array(indices) },
    roads: new Float32Array(roads.flat()),
    junctions: new Float32Array(junctions),
    rails: new Float32Array(rails),
  };
  return {
    data,
    buffers: [
      data.areas.buffer,
      data.buildings.positions.buffer,
      data.buildings.indices.buffer,
      data.roads.buffer,
      data.junctions.buffer,
      data.rails.buffer,
    ] as ArrayBuffer[],
  };
}

function eachPolygon(layer: Layer, use: (ring: Int16Array, holes: number[]) => void) {
  let start = 0;
  for (let i = 0; i < layer.parts.length; ) {
    let count = layer.parts[i++] & ~HOLE;
    const holes: number[] = [];
    while (i < layer.parts.length && layer.parts[i] & HOLE) {
      holes.push(count);
      count += layer.parts[i++] & ~HOLE;
    }
    use(layer.points.subarray(start * 2, (start + count) * 2), holes);
    start += count;
  }
}

function eachLine(layer: Layer, unit: number, use: (line: number[], index: number) => void) {
  let start = 0;
  layer.parts.forEach((count, index) => {
    use(Array.from(layer.points.subarray(start * 2, (start + count) * 2), (v) => v * unit), index);
    start += count;
  });
}

function addSegments(
  target: number[],
  line: number[],
  edge: number,
  kind: number,
  lanes: number,
  twoWay: number,
) {
  let along = 0;
  for (let i = 2; i < line.length; i += 2) {
    const [ax, ay, bx, by] = line.slice(i - 2, i + 2);
    if (ax === bx && ay === by) continue;
    target.push(ax, ay, bx, by, edge, kind, lanes, twoWay, along);
    along += Math.hypot(bx - ax, by - ay);
  }
}
