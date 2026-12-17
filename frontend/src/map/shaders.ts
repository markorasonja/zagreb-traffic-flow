const CAMERA = `
uniform vec2 center;
uniform vec2 zoom;
uniform float scale;
vec4 project(vec2 p) { return vec4((p - center) * zoom, 0.0, 1.0); }
`;

export const AREA_VERTEX = `#version 300 es
layout(location = 0) in vec2 position;
layout(location = 1) in float kind;
uniform vec3 colours[6];
${CAMERA}
out vec3 colour;
void main() {
  colour = colours[int(kind)];
  gl_Position = project(position);
}`;

export const BUILDING_VERTEX = `#version 300 es
layout(location = 0) in vec2 position;
uniform vec3 tint;
uniform vec2 shift;
${CAMERA}
out vec3 colour;
void main() {
  colour = tint;
  gl_Position = project(position + shift);
}`;

export const PLAIN_FRAGMENT = `#version 300 es
precision mediump float;
in vec3 colour;
uniform float opacity;
out vec4 result;
void main() { result = vec4(colour, opacity); }`;

/** Roads and rails are segments with round ends, so that they join smoothly. */
export const LINE_VERTEX = `#version 300 es
precision highp float;
precision highp int;
layout(location = 0) in vec2 corner;
layout(location = 1) in vec4 ends;
layout(location = 2) in vec4 road;
layout(location = 3) in float start;
uniform sampler2D states;
uniform bool casing;
uniform int mode;
uniform vec3 roadColour;
uniform vec3 mainColour;
uniform vec3 motorwayColour;
uniform vec3 casingColour;
uniform vec3 railColour;
uniform float night;
${CAMERA}
out vec2 local;
flat out float segment;
flat out float halfWidth;
flat out vec4 colour;
flat out float lanes;
out float along;
flat out float track;

const float LANE = 3.2;

// Slower traffic is darker, so the order is clear without telling hues apart.
vec3 congestion(float flow, float night) {
  vec3 slow = mix(vec3(0.97, 0.72, 0.25), vec3(1.0, 0.77, 0.32), night);
  vec3 jam = mix(vec3(0.87, 0.29, 0.16), vec3(0.95, 0.36, 0.22), night);
  vec3 stand = mix(vec3(0.50, 0.07, 0.15), vec3(0.72, 0.10, 0.22), night);
  return flow > 0.45 ? mix(jam, slow, (flow - 0.45) / 0.3) : mix(stand, jam, max(flow - 0.12, 0.0) / 0.33);
}

void main() {
  int edge = int(road.x);
  float kind = road.y;
  lanes = road.z;
  bool rail = kind > 7.5;
  track = rail ? smoothstep(1.2, 2.4, scale) : 0.0;
  vec2 state = texelFetch(states, ivec2(edge % 1024, edge / 1024), 0).rg * 255.0;

  // Roads are never thinner than this on the screen.
  float thinnest = rail ? 0.0 : mix(0.0, 1.0, smoothstep(0.02, 0.4, scale)) + kind * 0.28 * smoothstep(0.02, 0.15, scale) + (kind > 4.5 ? 0.35 : 0.0);
  float width = rail ? 2.2 : lanes * LANE + 0.6;
  float pixels = max(width * scale, thinnest);
  if (rail) pixels = max(width * scale, 0.8);
  float opacity = 1.0;
  if (kind < 2.5) opacity = smoothstep(0.07, 0.16, scale);
  else if (kind < 3.5) opacity = smoothstep(0.035, 0.07, scale);
  if (rail) opacity = kind > 8.5 ? 0.8 : smoothstep(0.1, 0.3, scale);

  vec3 base = kind > 6.5 ? motorwayColour : kind > 3.5 ? mainColour : roadColour;
  if (rail) base = railColour;
  if (casing) {
    base = casingColour;
    pixels += clamp(scale * 2.0, 1.0, 2.6);
    if (kind < 2.5) opacity *= smoothstep(0.2, 0.6, scale);
  } else if (!rail && mode > 0 && state.r > 0.5) {
    // Colours fade when single vehicles become visible.
    float strength = 1.0 - 0.72 * smoothstep(0.7, 2.2, scale);
    float flow = (state.r - 1.0) / 254.0;
    if (mode == 1) {
      float amount = 1.0 - smoothstep(0.6, 0.82, flow);
      base = mix(base, congestion(flow, night), amount * 0.95 * strength);
      if (amount > 0.1) { opacity = max(opacity, amount * smoothstep(0.02, 0.06, scale)); pixels = max(pixels, 1.6); }
    } else if (state.g > 0.5 && kind > 2.5) {
      // Red is worse and blue is better than without the change.
      float difference = (state.g - state.r) / 254.0;
      float amount = smoothstep(0.15, 0.45, abs(difference));
      vec3 changed = difference > 0.0 ? mix(vec3(0.80, 0.22, 0.20), vec3(0.96, 0.38, 0.33), night) : mix(vec3(0.13, 0.42, 0.78), vec3(0.35, 0.65, 1.0), night);
      base = mix(base, changed, amount * strength);
      if (amount > 0.1) { opacity = max(opacity, amount); pixels = max(pixels, 2.0); }
    }
  }

  halfWidth = pixels * 0.5 / scale;
  colour = vec4(base, opacity);
  vec2 direction = normalize(ends.zw - ends.xy);
  vec2 right = vec2(direction.y, -direction.x);
  segment = length(ends.zw - ends.xy);
  // Two-way roads are drawn once for every direction.
  float offset = !rail && road.w > 0.5 ? max(lanes * LANE * 0.5, (casing ? pixels - 1.0 : pixels) * 0.45 / scale) : 0.0;
  float edgeWidth = halfWidth + 1.0 / scale;
  local = vec2(corner.x * (segment + 2.0 * edgeWidth) - edgeWidth, (corner.y * 2.0 - 1.0) * edgeWidth);
  along = start + local.x;
  gl_Position = opacity < 0.01 ? vec4(2.0) : project(ends.xy + direction * local.x + right * (offset + local.y));
}`;

export const LINE_FRAGMENT = `#version 300 es
precision highp float;
in vec2 local;
in float along;
flat in float segment;
flat in float halfWidth;
flat in vec4 colour;
flat in float lanes;
flat in float track;
uniform float scale;
uniform bool casing;
uniform vec3 markingColour;
uniform float markings;
out vec4 result;
void main() {
  float outside = local.x < 0.0 ? -local.x : max(local.x - segment, 0.0);
  float distance = length(vec2(outside, local.y)) - halfWidth;
  float alpha = clamp(0.5 - distance * scale, 0.0, 1.0) * colour.a;
  // Two rails become visible from near.
  float rail = clamp(0.5 - (abs(abs(local.y) - 0.6) - 0.1) * scale, 0.0, 1.0);
  alpha *= mix(1.0, 0.12 + 0.88 * rail, track);
  if (alpha < 0.01) discard;
  vec3 shade = colour.rgb;
  if (!casing && markings > 0.0 && lanes > 1.5 && outside == 0.0) {
    float across = (local.y / halfWidth * 0.5 + 0.5) * lanes;
    float line = abs(fract(across + 0.5) - 0.5) * 3.2;
    bool between = across > 0.5 && across < lanes - 0.5;
    if (between && fract(along / 9.0) < 0.42) {
      shade = mix(shade, markingColour, (1.0 - smoothstep(0.07, 0.07 + 1.0 / scale, line)) * markings);
    }
  }
  result = vec4(shade, alpha);
}`;

export const VEHICLE_VERTEX = `#version 300 es
precision highp float;
layout(location = 0) in vec2 corner;
layout(location = 1) in vec4 path;
layout(location = 2) in vec4 body;
layout(location = 3) in vec4 paint;
uniform float progress;
uniform float smallest;
${CAMERA}
out vec2 local;
flat out vec2 halfSize;
flat out vec3 colour;
flat out float state;
flat out float big;
void main() {
  vec2 position = mix(path.xy, path.zw, progress);
  float angle = mix(body.x, body.y, progress);
  vec2 size = vec2(body.z, body.w);
  float pixels = size.x * scale;
  big = smoothstep(5.0, 12.0, pixels);
  // From afar vehicles are round dots.
  float dot = max(smallest, 0.0) / scale;
  size = mix(vec2(max(size.x * 0.8, dot), max(size.y, dot)), size, big);
  halfSize = size * 0.5;
  float margin = mix(1.0, 2.0, big) / scale + (big > 0.5 ? 0.3 : 0.0);
  vec2 extent = halfSize + margin;
  local = (corner * 2.0 - 1.0) * extent;
  vec2 direction = vec2(cos(angle), sin(angle));
  colour = paint.rgb;
  state = paint.a * 255.0;
  gl_Position = project(position + direction * local.x + vec2(direction.y, -direction.x) * local.y);
}`;

export const VEHICLE_FRAGMENT = `#version 300 es
precision highp float;
in vec2 local;
flat in vec2 halfSize;
flat in vec3 colour;
flat in float state;
flat in float big;
uniform float scale;
uniform float night;
out vec4 result;
float box(vec2 p, vec2 size, float radius) {
  vec2 q = abs(p) - size + radius;
  return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - radius;
}
void main() {
  float radius = min(halfSize.x, halfSize.y) * mix(1.0, 0.45, big);
  float distance = box(local, halfSize, radius);
  float alpha = clamp(0.5 - distance * scale, 0.0, 1.0);
  vec3 shade = colour;
  bool braking = mod(state, 2.0) > 0.5;
  bool large = state > 3.5;
  if (big > 0.0) {
    vec2 p = local / halfSize;
    vec3 glass = mix(vec3(0.16, 0.20, 0.26), vec3(0.07, 0.10, 0.15), night);
    float front = large ? step(0.88, p.x) * step(p.x, 0.97) : step(0.18, p.x) * step(p.x, 0.5);
    float rear = large ? 0.0 : step(-0.78, p.x) * step(p.x, -0.52);
    float inside = step(abs(p.y), 0.78);
    shade = mix(shade, glass, (front + rear) * inside * big);
    if (large && abs(p.y) < 0.55 && abs(p.x) < 0.8) shade = mix(shade, shade * 1.08 + 0.04, big);
    float lamps = step(0.45, abs(p.y));
    if (p.x < -0.9) shade = mix(shade, braking ? vec3(1.0, 0.12, 0.08) : vec3(0.55, 0.08, 0.07), lamps * big);
    if (p.x > 0.92) shade = mix(shade, vec3(1.0, 0.97, 0.84), lamps * big * (0.4 + 0.6 * night));
    // A thin outline separates light vehicles from the road.
    shade *= 1.0 - 0.35 * big * smoothstep(-1.4, 0.0, distance * scale) * (1.0 - night);
  }
  if (alpha < 0.01) discard;
  result = vec4(shade, alpha);
}`;

/** Headlights, traffic lights and people are soft or sharp circles. */
export const DOT_VERTEX = `#version 300 es
precision highp float;
layout(location = 0) in vec2 corner;
layout(location = 1) in vec3 circle;
layout(location = 2) in vec4 paint;
${CAMERA}
out vec2 local;
out vec4 colour;
flat out float radius;
void main() {
  radius = circle.z;
  float extent = radius + 1.0 / scale;
  local = (corner * 2.0 - 1.0) * extent;
  colour = paint;
  gl_Position = project(circle.xy + local);
}`;

export const DOT_FRAGMENT = `#version 300 es
precision highp float;
in vec2 local;
in vec4 colour;
flat in float radius;
uniform float scale;
out vec4 result;
void main() {
  float alpha = clamp(0.5 - (length(local) - radius) * scale, 0.0, 1.0) * colour.a;
  if (alpha < 0.01) discard;
  result = vec4(colour.rgb, alpha);
}`;

export const BEAM_VERTEX = `#version 300 es
precision highp float;
layout(location = 0) in vec2 corner;
layout(location = 1) in vec4 path;
layout(location = 2) in vec4 body;
uniform float progress;
${CAMERA}
out vec2 local;
void main() {
  vec2 position = mix(path.xy, path.zw, progress);
  float angle = mix(body.x, body.y, progress);
  vec2 direction = vec2(cos(angle), sin(angle));
  local = vec2(corner.x, corner.y * 2.0 - 1.0);
  gl_Position = project(position + direction * (body.z * 0.45 + local.x * 16.0) + vec2(direction.y, -direction.x) * local.y * (1.2 + local.x * 4.0));
}`;

export const BEAM_FRAGMENT = `#version 300 es
precision highp float;
in vec2 local;
uniform float opacity;
out vec4 result;
void main() {
  float light = (1.0 - local.x) * (1.0 - local.x) * (1.0 - local.y * local.y);
  result = vec4(1.0, 0.93, 0.72, light * opacity);
}`;
