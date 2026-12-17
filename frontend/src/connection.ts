import type { Command, Sample, StateMessage } from "./api";
import { Frame } from "./map/frames";

const RETRY_DELAY = 1500;
const FRAME_MESSAGE = 1;

export type Simulation = {
  connected: boolean;
  state: StateMessage | null;
  samples: Sample[];
  twinSamples: Sample[];
};

/** Connection receives the simulation and sends commands. */
export class Connection {
  frame: Frame | null = null;
  flow: { now: Uint8Array; before: Uint8Array | null; version: number } | null = null;
  private simulation: Simulation = { connected: false, state: null, samples: [], twinSamples: [] };
  private socket: WebSocket | null = null;
  private retry = 0;
  private receivedAt = 0;
  private interval = 60;
  private view: Command | null = null;
  private readonly listeners = new Set<() => void>();

  open() {
    const protocol = location.protocol === "https:" ? "wss" : "ws";
    const socket = new WebSocket(`${protocol}://${location.host}/ws`);
    socket.binaryType = "arraybuffer";
    socket.onopen = () => {
      if (this.view) this.send(this.view);
    };
    socket.onmessage = ({ data }) => {
      if (typeof data === "string") this.receiveState(JSON.parse(data));
      else this.receiveBinary(data);
    };
    socket.onclose = () => {
      if (this.socket !== socket) return;
      this.update({ ...this.simulation, connected: false });
      this.retry = window.setTimeout(() => this.open(), RETRY_DELAY);
    };
    this.socket = socket;
  }

  close() {
    clearTimeout(this.retry);
    const { socket } = this;
    this.socket = null;
    socket?.close();
  }

  send(command: Command) {
    if (command.type === "view") this.view = command;
    if (this.socket?.readyState === WebSocket.OPEN) this.socket.send(JSON.stringify(command));
  }

  readonly subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  readonly current = () => this.simulation;

  /** progress returns how far vehicles are between the last two frames. */
  progress(now: number): number {
    return Math.min(1, (now - this.receivedAt) / this.interval);
  }

  private update(simulation: Simulation) {
    this.simulation = simulation;
    for (const listener of this.listeners) listener();
  }

  private receiveState(state: StateMessage) {
    const { samples, twinSamples } = this.simulation;
    this.update({
      connected: true,
      state,
      samples: continued(samples, state),
      twinSamples: state.twin ? continued(twinSamples, state.twin) : [],
    });
  }

  private receiveBinary(data: ArrayBuffer) {
    const type = new Uint8Array(data, 0, 2);
    if (type[0] === FRAME_MESSAGE) {
      const now = performance.now();
      this.frame = new Frame(data, this.frame, this.progress(now));
      const gap = Math.min(400, now - this.receivedAt);
      this.interval += (gap * 1.1 - this.interval) * 0.2;
      this.receivedAt = now;
      return;
    }
    const count = new DataView(data).getUint32(4, true);
    this.flow = {
      now: new Uint8Array(data, 8, count),
      before: type[1] ? new Uint8Array(data, 8 + count, count) : null,
      version: (this.flow?.version ?? 0) + 1,
    };
  }
}

function continued(samples: Sample[], { first, samples: added }: { first: number; samples: Sample[] | null }) {
  if (first === samples.length && !added?.length) return samples;
  return [...samples.slice(0, first), ...(added ?? [])];
}
