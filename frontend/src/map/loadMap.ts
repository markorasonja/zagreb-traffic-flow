import type { MapData } from "./mapWorker";

export function loadMap(): Promise<MapData> {
  return new Promise((resolve, reject) => {
    const worker = new Worker(new URL("./mapWorker.ts", import.meta.url), { type: "module" });
    worker.onmessage = ({ data }: MessageEvent<{ data?: MapData; error?: string }>) => {
      if (data.data) resolve(data.data);
      else reject(new Error(data.error));
      worker.terminate();
    };
    worker.onerror = (event) => reject(new Error(event.message));
    worker.postMessage("/map.bin");
  });
}
