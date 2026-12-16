export type Point = { x: number; y: number };

export type Road = { id: string; points: Point[] };

export type Vehicle = {
  id: number;
  roadId: string;
  position: number;
  speed: number;
  length: number;
};

export type Signal = {
  roadId: string;
  position: number;
  light: "green" | "yellow" | "red";
};

export type Network = { type: "network"; roads: Road[] };

export type Snapshot = {
  type: "snapshot";
  time: number;
  running: boolean;
  waiting: number;
  arrived: number;
  signals: Signal[];
  vehicles: Vehicle[];
};

export type ServerMessage = Network | Snapshot;

export type Command = "start" | "pause" | "reset" | "brake";
