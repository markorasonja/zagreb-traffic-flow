export type Point = { x: number; y: number };
export type Size = { width: number; height: number };

const LIMITS = { minX: -15500, maxX: 14500, minY: -10000, maxY: 12200 };
const MAX_SCALE = 16;

/** Camera converts between metres on the map and pixels on the screen. */
export class Camera {
  x = 0;
  y = -500;
  /** Pixels per metre. */
  scale = 0.06;
  size: Size = { width: 1, height: 1 };
  private flight: { from: [number, number, number]; to: [number, number, number]; start: number } | null = null;

  toScreen(x: number, y: number): Point {
    return {
      x: (x - this.x) * this.scale + this.size.width / 2,
      y: (this.y - y) * this.scale + this.size.height / 2,
    };
  }

  toMap(x: number, y: number): Point {
    return {
      x: (x - this.size.width / 2) / this.scale + this.x,
      y: this.y - (y - this.size.height / 2) / this.scale,
    };
  }

  pan(dx: number, dy: number) {
    this.flight = null;
    this.x -= dx / this.scale;
    this.y += dy / this.scale;
    this.limit();
  }

  /** zoom keeps the point under the pointer in place. */
  zoom(factor: number, at: Point) {
    this.flight = null;
    const before = this.toMap(at.x, at.y);
    this.scale = Math.min(MAX_SCALE, Math.max(this.minScale(), this.scale * factor));
    const after = this.toMap(at.x, at.y);
    this.x += before.x - after.x;
    this.y += before.y - after.y;
    this.limit();
  }

  resize(size: Size) {
    const first = this.size.width === 1;
    this.size = size;
    if (first) this.scale = this.minScale() * 1.25;
    this.limit();
  }

  flyTo(x: number, y: number, scale: number) {
    this.flight = { from: [this.x, this.y, this.scale], to: [x, y, scale], start: performance.now() };
  }

  /** animate returns whether the camera is moving. */
  animate(now: number): boolean {
    if (!this.flight) return false;
    const { from, to, start } = this.flight;
    const t = Math.min((now - start) / 900, 1);
    const eased = t < 0.5 ? 4 * t ** 3 : 1 - (2 - 2 * t) ** 3 / 2;
    this.scale = from[2] * (to[2] / from[2]) ** eased;
    this.x = from[0] + (to[0] - from[0]) * eased;
    this.y = from[1] + (to[1] - from[1]) * eased;
    if (t === 1) this.flight = null;
    this.limit();
    return true;
  }

  bounds(margin = 0) {
    const halfWidth = (this.size.width / 2 / this.scale) * (1 + margin);
    const halfHeight = (this.size.height / 2 / this.scale) * (1 + margin);
    return {
      minX: this.x - halfWidth,
      maxX: this.x + halfWidth,
      minY: this.y - halfHeight,
      maxY: this.y + halfHeight,
    };
  }

  private minScale() {
    return Math.max(
      this.size.width / (LIMITS.maxX - LIMITS.minX),
      this.size.height / (LIMITS.maxY - LIMITS.minY),
    );
  }

  private limit() {
    this.scale = Math.max(this.scale, this.minScale());
    const halfWidth = this.size.width / 2 / this.scale;
    const halfHeight = this.size.height / 2 / this.scale;
    this.x = Math.min(LIMITS.maxX - halfWidth, Math.max(LIMITS.minX + halfWidth, this.x));
    this.y = Math.min(LIMITS.maxY - halfHeight, Math.max(LIMITS.minY + halfHeight, this.y));
  }
}
