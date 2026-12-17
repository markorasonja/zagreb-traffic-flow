export type Weather = "dry" | "rain" | "snow" | "fog";

export type Settings = {
  demand: number;
  weather: Weather;
  pedestrians: number;
  incidents: number;
  transit: boolean;
  cycle: number;
  informed: number;
  caution: number;
};

export type Sample = {
  time: number;
  vehicles: number;
  waiting: number;
  stopped: number;
  speed: number;
  trip: number;
  delay: number;
  arrived: number;
  late: number;
  spent: number;
  bridges: number[];
};

export type Totals = {
  started: number;
  arrived: number;
  abandoned: number;
  towed: number;
  crashes: number;
  breakdowns: number;
  spent: number;
  distance: number;
  tripTime: number;
  bridges: number[];
};

type History = { first: number; samples: Sample[] | null };

export type StateMessage = History & {
  type: "state";
  generation: number;
  time: number;
  running: boolean;
  rate: number;
  measured: number;
  readyAt: number;
  startedAt: number;
  settings: Settings;
  closed: number[];
  trams: number;
  buses: number;
  totals: Totals;
  twin: (History & { start: number; totals: Totals }) | null;
};

export type BridgeResult = {
  name: string;
  median: number;
  low: number;
  high: number;
  worst: number;
  vehicles: number;
};

export type City = {
  bridges: { name: string; x: number; y: number }[];
  entrances: { name: string; x: number; y: number; daily: number; counted: boolean }[];
  lines: string[];
  people: number;
  trips: number;
  results: { minutes: number; noise: number; bridges: BridgeResult[]; variants: { extra: number[] }[] } | null;
};

export type View = { minX: number; minY: number; maxX: number; maxY: number; detail: boolean };

export type Command =
  | { type: "view"; view: View }
  | { type: "run"; running: boolean }
  | { type: "rate"; rate: number }
  | { type: "settings"; settings: Settings }
  | { type: "bridge"; bridge: number; closed: boolean }
  | { type: "incident"; x: number; y: number; crash: boolean }
  | { type: "endComparison" }
  | { type: "restart"; hour: number; seed?: number };

export async function loadCity(): Promise<City> {
  const response = await fetch("/api/city");
  if (!response.ok) throw new Error(`The city could not be loaded (${response.status})`);
  return response.json();
}
