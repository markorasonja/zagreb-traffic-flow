type Colour = [number, number, number];

export type Theme = {
  ground: Colour;
  /** Homes, work, grass, parks, forest and water. */
  areas: Colour[];
  building: Colour;
  shadow: Colour;
  road: Colour;
  mainRoad: Colour;
  motorway: Colour;
  casing: Colour;
  marking: Colour;
  rail: Colour;
  text: string;
  halo: string;
  night: number;
};

const day = {
  ground: "#f1eee6",
  areas: ["#ebe6dc", "#e4e0dc", "#dde6c9", "#cfe0b6", "#bfd5a7", "#a3cbdd"],
  building: "#d8cfc2",
  shadow: "#b3a896",
  road: "#ffffff",
  mainRoad: "#fffdf6",
  motorway: "#fff3d6",
  casing: "#c6bcab",
  marking: "#c9c2b5",
  rail: "#a39b8f",
};

const night: typeof day = {
  ground: "#161d28",
  areas: ["#1a222e", "#1d2430", "#1a2a2a", "#193129", "#162e26", "#143b55"],
  building: "#2a3545",
  shadow: "#090c11",
  road: "#3b4658",
  mainRoad: "#465266",
  motorway: "#4a5160",
  casing: "#0c1016",
  marking: "#5d6878",
  rail: "#4b5461",
};

function parse(colour: string): Colour {
  const value = parseInt(colour.slice(1), 16);
  return [(value >> 16) / 255, ((value >> 8) & 255) / 255, (value & 255) / 255];
}

const snow: typeof day = {
  ...day,
  ground: "#f3f5f7",
  areas: ["#eceff2", "#e6e9ed", "#eef2f2", "#e6edea", "#d3ddd8", "#b4cbd9"],
  building: "#d3d6da",
  shadow: "#a9b0b8",
};

/** themeAt mixes the day and night colours. Night is between 0 and 1. */
export function themeAt(amount: number, snowing: boolean): Theme {
  const light = snowing ? snow : day;
  const mix = (a: string, b: string): Colour => {
    const from = parse(a);
    const to = parse(b);
    return [0, 1, 2].map((i) => from[i] + (to[i] - from[i]) * amount) as Colour;
  };
  return {
    ground: mix(light.ground, night.ground),
    areas: light.areas.map((colour, i) => mix(colour, night.areas[i])),
    building: mix(light.building, night.building),
    shadow: mix(light.shadow, night.shadow),
    road: mix(light.road, night.road),
    mainRoad: mix(light.mainRoad, night.mainRoad),
    motorway: mix(light.motorway, night.motorway),
    casing: mix(light.casing, night.casing),
    marking: mix(light.marking, night.marking),
    rail: mix(light.rail, night.rail),
    text: amount > 0.5 ? "#dfe6ee" : "#3d3a34",
    halo: amount > 0.5 ? "rgba(16, 21, 29, 0.85)" : "rgba(250, 248, 242, 0.9)",
    night: amount,
  };
}

/** nightAt returns how dark it is at a time of day in seconds. */
export function nightAt(time: number): number {
  const hour = (time / 3600) % 24;
  const ramp = (from: number, to: number) => Math.min(1, Math.max(0, (hour - from) / (to - from)));
  return 1 - ramp(5.8, 7) + ramp(18.5, 20);
}
