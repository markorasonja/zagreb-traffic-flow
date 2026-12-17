import type { Camera } from "./camera";
import type { Frame } from "./frames";
import { SEGMENT_SIZE, type MapData } from "./mapWorker";
import * as shaders from "./shaders";
import type { Theme } from "./theme";

const STATES_WIDTH = 1024;
export const VEHICLE_SIZE = 9;
const DOT_SIZE = 7;

export type Mode = "plain" | "flow" | "difference";

type Program = { program: WebGLProgram; uniform: (name: string) => WebGLUniformLocation | null };
type Batch = { array: WebGLVertexArrayObject; count: number };

/** Renderer draws the map and everything that moves with WebGL. */
export class Renderer {
  private readonly gl: WebGL2RenderingContext;
  private readonly corners: WebGLBuffer;
  private readonly area: Program;
  private readonly building: Program;
  private readonly line: Program;
  private readonly vehicle: Program;
  private readonly dot: Program;
  private readonly beam: Program;
  private readonly areas: Batch;
  private readonly buildings: Batch;
  private readonly roads: Batch;
  private readonly junctions: Batch;
  private readonly rails: Batch;
  private readonly states: WebGLTexture;
  private readonly stateData: Uint8Array;
  private readonly vehicles: Batch;
  private readonly vehicleBuffer: WebGLBuffer;
  private readonly dots: Batch;
  private readonly dotBuffer: WebGLBuffer;
  private shownFrame: Frame | null = null;

  constructor(canvas: HTMLCanvasElement, map: MapData) {
    const gl = canvas.getContext("webgl2", { antialias: true, alpha: false, powerPreference: "high-performance" });
    if (!gl) throw new Error("WebGL 2 is not available in this browser");
    this.gl = gl;
    gl.enable(gl.BLEND);
    gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA);

    this.area = this.compile(shaders.AREA_VERTEX, shaders.PLAIN_FRAGMENT);
    this.building = this.compile(shaders.BUILDING_VERTEX, shaders.PLAIN_FRAGMENT);
    this.line = this.compile(shaders.LINE_VERTEX, shaders.LINE_FRAGMENT);
    this.vehicle = this.compile(shaders.VEHICLE_VERTEX, shaders.VEHICLE_FRAGMENT);
    this.dot = this.compile(shaders.DOT_VERTEX, shaders.DOT_FRAGMENT);
    this.beam = this.compile(shaders.BEAM_VERTEX, shaders.BEAM_FRAGMENT);

    this.corners = this.buffer(new Float32Array([0, 0, 1, 0, 0, 1, 1, 1]));
    this.areas = { array: this.vertices(map.areas, [2, 1]), count: map.areas.length / 3 };
    this.buildings = { array: this.vertices(map.buildings.positions, [2]), count: map.buildings.indices.length };
    const indices = gl.createBuffer();
    gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, indices);
    gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, map.buildings.indices, gl.STATIC_DRAW);
    this.roads = this.segments(map.roads);
    this.junctions = this.segments(map.junctions);
    this.rails = this.segments(map.rails);
    this.vehicleBuffer = gl.createBuffer();
    this.vehicles = { array: this.vehicleArray(), count: 0 };
    this.dotBuffer = gl.createBuffer();
    this.dots = { array: this.instances(this.dotBuffer, [3, 4], DOT_SIZE), count: 0 };

    const height = Math.ceil(map.edgeCount / STATES_WIDTH);
    this.stateData = new Uint8Array(STATES_WIDTH * height * 2);
    this.states = gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, this.states);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST);
    gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RG8, STATES_WIDTH, height, 0, gl.RG, gl.UNSIGNED_BYTE, this.stateData);
  }

  /** setStates updates the colours of roads: now, and without the user's changes. */
  setStates(now: Uint8Array, before: Uint8Array | null) {
    for (let i = 0; i < now.length; i++) {
      this.stateData[i * 2] = now[i];
      this.stateData[i * 2 + 1] = before ? before[i] : 0;
    }
    const { gl } = this;
    gl.bindTexture(gl.TEXTURE_2D, this.states);
    const height = this.stateData.length / 2 / STATES_WIDTH;
    gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, STATES_WIDTH, height, gl.RG, gl.UNSIGNED_BYTE, this.stateData);
  }

  draw(camera: Camera, theme: Theme, mode: Mode, frame: Frame | null, progress: number, ratio: number) {
    const { gl } = this;
    const { scale } = camera;
    gl.viewport(0, 0, gl.drawingBufferWidth, gl.drawingBufferHeight);
    gl.clearColor(...theme.ground, 1);
    gl.clear(gl.COLOR_BUFFER_BIT);

    this.use(this.area, camera);
    gl.uniform3fv(this.area.uniform("colours"), theme.areas.flat());
    gl.uniform1f(this.area.uniform("opacity"), 1);
    gl.bindVertexArray(this.areas.array);
    gl.drawArrays(gl.TRIANGLES, 0, this.areas.count);

    const visible = Math.min(1, Math.max(0, (scale - 0.09) / 0.16));
    if (visible > 0) {
      this.use(this.building, camera);
      gl.bindVertexArray(this.buildings.array);
      if (scale > 0.5) {
        gl.uniform1f(this.building.uniform("opacity"), 0.45 * visible);
        gl.uniform3fv(this.building.uniform("tint"), theme.shadow);
        gl.uniform2f(this.building.uniform("shift"), 2.4, -2.4);
        gl.drawElements(gl.TRIANGLES, this.buildings.count, gl.UNSIGNED_INT, 0);
      }
      gl.uniform1f(this.building.uniform("opacity"), visible);
      gl.uniform3fv(this.building.uniform("tint"), theme.building);
      gl.uniform2f(this.building.uniform("shift"), 0, 0);
      gl.drawElements(gl.TRIANGLES, this.buildings.count, gl.UNSIGNED_INT, 0);
    }
    this.drawLines(camera, theme, mode);
    if (frame) this.drawMoving(camera, theme, frame, progress, ratio);
  }

  private drawLines(camera: Camera, theme: Theme, mode: Mode) {
    const { gl, line } = this;
    this.use(line, camera);
    gl.uniform1i(line.uniform("mode"), ["plain", "flow", "difference"].indexOf(mode));
    gl.uniform1f(line.uniform("night"), theme.night);
    gl.uniform3fv(line.uniform("roadColour"), theme.road);
    gl.uniform3fv(line.uniform("mainColour"), theme.mainRoad);
    gl.uniform3fv(line.uniform("motorwayColour"), theme.motorway);
    gl.uniform3fv(line.uniform("casingColour"), theme.casing);
    gl.uniform3fv(line.uniform("railColour"), theme.rail);
    gl.uniform3fv(line.uniform("markingColour"), theme.marking);
    gl.uniform1f(line.uniform("markings"), Math.min(1, Math.max(0, (camera.scale - 1.2) / 1.5)));
    gl.bindTexture(gl.TEXTURE_2D, this.states);
    const draw = (batch: Batch) => {
      gl.bindVertexArray(batch.array);
      gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, batch.count);
    };
    const close = camera.scale > 0.5;
    gl.uniform1i(line.uniform("casing"), 1);
    if (close) draw(this.junctions);
    draw(this.roads);
    gl.uniform1i(line.uniform("casing"), 0);
    if (close) draw(this.junctions);
    draw(this.roads);
    draw(this.rails);
  }

  private drawMoving(camera: Camera, theme: Theme, frame: Frame, progress: number, ratio: number) {
    const { gl } = this;
    const { scale } = camera;
    if (frame !== this.shownFrame) {
      gl.bindBuffer(gl.ARRAY_BUFFER, this.vehicleBuffer);
      gl.bufferData(gl.ARRAY_BUFFER, frame.vehicles, gl.STREAM_DRAW);
      this.vehicles.count = frame.vehicles.length / VEHICLE_SIZE;
      this.shownFrame = frame;
    }
    const dots = frame.dots(progress, scale, theme.night);
    gl.bindBuffer(gl.ARRAY_BUFFER, this.dotBuffer);
    gl.bufferData(gl.ARRAY_BUFFER, dots, gl.STREAM_DRAW);
    this.use(this.dot, camera);
    gl.bindVertexArray(this.dots.array);
    gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, dots.length / DOT_SIZE);

    if (theme.night > 0.2 && scale > 0.8) {
      this.use(this.beam, camera);
      gl.uniform1f(this.beam.uniform("progress"), progress);
      gl.uniform1f(this.beam.uniform("opacity"), 0.3 * theme.night);
      gl.blendFunc(gl.SRC_ALPHA, gl.ONE);
      gl.bindVertexArray(this.vehicles.array);
      gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, this.vehicles.count);
      gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA);
    }
    this.use(this.vehicle, camera);
    gl.uniform1f(this.vehicle.uniform("progress"), progress);
    gl.uniform1f(this.vehicle.uniform("night"), theme.night);
    const smallest = 1.1 + Math.min(1, scale / 0.5) * 1.9;
    gl.uniform1f(this.vehicle.uniform("smallest"), ratio > 1 ? smallest : smallest + 0.4);
    gl.bindVertexArray(this.vehicles.array);
    gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, this.vehicles.count);
  }

  private use({ program, uniform }: Program, camera: Camera) {
    const { gl } = this;
    gl.useProgram(program);
    gl.uniform2f(uniform("center"), camera.x, camera.y);
    gl.uniform2f(uniform("zoom"), (2 * camera.scale) / camera.size.width, (2 * camera.scale) / camera.size.height);
    gl.uniform1f(uniform("scale"), camera.scale);
  }

  private compile(vertex: string, fragment: string): Program {
    const { gl } = this;
    const program = gl.createProgram();
    for (const [type, source] of [
      [gl.VERTEX_SHADER, vertex],
      [gl.FRAGMENT_SHADER, fragment],
    ] as const) {
      const shader = gl.createShader(type)!;
      gl.shaderSource(shader, source);
      gl.compileShader(shader);
      if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(shader) ?? "");
      gl.attachShader(program, shader);
    }
    gl.linkProgram(program);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(program) ?? "");
    const locations = new Map<string, WebGLUniformLocation | null>();
    return {
      program,
      uniform: (name) => {
        if (!locations.has(name)) locations.set(name, gl.getUniformLocation(program, name));
        return locations.get(name)!;
      },
    };
  }

  private buffer(data: Float32Array): WebGLBuffer {
    const { gl } = this;
    const buffer = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
    gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW);
    return buffer;
  }

  private vertices(data: Float32Array, sizes: number[]): WebGLVertexArrayObject {
    const { gl } = this;
    const array = gl.createVertexArray();
    gl.bindVertexArray(array);
    this.buffer(data);
    const stride = sizes.reduce((a, b) => a + b) * 4;
    let offset = 0;
    sizes.forEach((size, location) => {
      gl.enableVertexAttribArray(location);
      gl.vertexAttribPointer(location, size, gl.FLOAT, false, stride, offset);
      offset += size * 4;
    });
    return array;
  }

  /** instances describes data with one entry per drawn rectangle. */
  private instances(buffer: WebGLBuffer, sizes: number[], stride: number): WebGLVertexArrayObject {
    const { gl } = this;
    const array = gl.createVertexArray();
    gl.bindVertexArray(array);
    gl.bindBuffer(gl.ARRAY_BUFFER, this.corners);
    gl.enableVertexAttribArray(0);
    gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
    let offset = 0;
    sizes.forEach((size, i) => {
      gl.enableVertexAttribArray(i + 1);
      gl.vertexAttribPointer(i + 1, size, gl.FLOAT, false, stride * 4, offset);
      gl.vertexAttribDivisor(i + 1, 1);
      offset += size * 4;
    });
    return array;
  }

  private vehicleArray(): WebGLVertexArrayObject {
    const { gl } = this;
    const array = this.instances(this.vehicleBuffer, [4, 4], VEHICLE_SIZE);
    // Colours and lamps are packed into the last number.
    gl.enableVertexAttribArray(3);
    gl.vertexAttribPointer(3, 4, gl.UNSIGNED_BYTE, true, VEHICLE_SIZE * 4, 32);
    gl.vertexAttribDivisor(3, 1);
    return array;
  }

  private segments(data: Float32Array): Batch {
    return {
      array: this.instances(this.buffer(data), [4, 4, 1], SEGMENT_SIZE),
      count: data.length / SEGMENT_SIZE,
    };
  }
}
