import type { Camera } from "./camera";
import type { Label } from "./mapWorker";
import type { Theme } from "./theme";

type Style = { from: number; to: number; size: number; weight: number; capitals?: boolean; rotated?: boolean };

// Labels of earlier kinds are more important.
const STYLES: Record<string, Style> = {
  city: { from: 0, to: 0.09, size: 20, weight: 700, capitals: true },
  suburb: { from: 0.05, to: 0.6, size: 13, weight: 650, capitals: true },
  quarter: { from: 0.075, to: 0.9, size: 12, weight: 600 },
  village: { from: 0.07, to: 0.9, size: 12, weight: 500 },
  neighbourhood: { from: 0.16, to: 1.2, size: 11, weight: 500 },
  avenue: { from: 0.2, to: 99, size: 11.5, weight: 600, rotated: true },
  road: { from: 0.45, to: 99, size: 11, weight: 500, rotated: true },
  street: { from: 1, to: 99, size: 10.5, weight: 450, rotated: true },
};
const ORDER = Object.keys(STYLES);
const CELL = 40;

export function sortLabels(labels: Label[]): Label[] {
  return labels
    .filter(({ kind }) => kind in STYLES)
    .sort((a, b) => ORDER.indexOf(a.kind) - ORDER.indexOf(b.kind));
}

const widths = new Map<string, number>();

/** drawLabels writes names that fit without overlapping. Labels must be sorted. */
export function drawLabels(
  context: CanvasRenderingContext2D,
  labels: Label[],
  camera: Camera,
  theme: Theme,
  ratio: number,
) {
  const { width, height } = camera.size;
  context.setTransform(ratio, 0, 0, ratio, 0, 0);
  context.clearRect(0, 0, width, height);
  context.textAlign = "center";
  context.textBaseline = "middle";
  context.lineJoin = "round";
  context.strokeStyle = theme.halo;
  context.fillStyle = theme.text;
  const taken = new Set<number>();
  let font = "";

  for (const label of labels) {
    const style = STYLES[label.kind];
    if (camera.scale < style.from || camera.scale > style.to) continue;
    const { x, y } = camera.toScreen(label.x, label.y);
    if (x < -50 || x > width + 50 || y < -20 || y > height + 20) continue;
    const text = style.capitals ? label.name.toUpperCase() : label.name;
    const nextFont = `${style.weight} ${style.size}px system-ui, sans-serif`;
    if (font !== nextFont) context.font = font = nextFont;
    let textWidth = widths.get(font + text);
    if (textWidth === undefined) widths.set(font + text, (textWidth = context.measureText(text).width));

    let angle = style.rotated ? -(label.angle ?? 0) : 0;
    if (angle > Math.PI / 2) angle -= Math.PI;
    if (angle < -Math.PI / 2) angle += Math.PI;
    const cells = cellsAlong(x, y, textWidth + 16, angle);
    if (cells.some((cell) => taken.has(cell))) continue;
    for (const cell of cells) taken.add(cell);

    context.globalAlpha = Math.min(1, (camera.scale / style.from - 1) * 5 + 0.2) * (label.kind === "street" ? 0.8 : 0.95);
    context.setTransform(ratio, 0, 0, ratio, x * ratio, y * ratio);
    context.rotate(angle);
    context.lineWidth = 3;
    context.strokeText(text, 0, 0);
    context.fillText(text, 0, 0);
  }
  context.globalAlpha = 1;
}

function cellsAlong(x: number, y: number, length: number, angle: number): number[] {
  const cells: number[] = [];
  const steps = Math.ceil(length / (CELL / 2));
  for (let i = 0; i <= steps; i++) {
    const along = (i / steps - 0.5) * length;
    const column = Math.floor((x + Math.cos(angle) * along) / CELL) + 100;
    const row = Math.floor((y + Math.sin(angle) * along) / (CELL / 2)) + 100;
    cells.push(row * 10000 + column);
  }
  return cells;
}
