import { useCallback, useEffect, useRef, useState } from "react";
import { addSnapshot, type Timeline } from "./interpolation";
import type { Command, Network, ServerMessage } from "./messages";

const RECONNECT_DELAY_MS = 1000;

export function useSimulation() {
  const [connected, setConnected] = useState(false);
  const [network, setNetwork] = useState<Network | null>(null);
  const [time, setTime] = useState(0);
  const [running, setRunning] = useState(false);
  const timeline = useRef<Timeline | null>(null);
  const socket = useRef<WebSocket | null>(null);

  useEffect(() => {
    let closed = false;
    let retry: number | undefined;

    function connect() {
      const ws = new WebSocket("/ws");
      socket.current = ws;

      ws.onopen = () => setConnected(true);
      ws.onmessage = (event) => {
        const message = JSON.parse(event.data) as ServerMessage;
        if (message.type === "network") {
          timeline.current = null;
          setNetwork(message);
          return;
        }
        timeline.current = addSnapshot(timeline.current, message, performance.now());
        setTime(message.time);
        setRunning(message.running);
      };
      ws.onclose = () => {
        if (closed) return;
        setConnected(false);
        retry = window.setTimeout(connect, RECONNECT_DELAY_MS);
      };
    }

    connect();
    return () => {
      closed = true;
      window.clearTimeout(retry);
      const ws = socket.current;
      if (ws) {
        ws.onopen = ws.onmessage = ws.onclose = null;
        ws.close();
      }
    };
  }, []);

  const send = useCallback((type: Command) => {
    if (socket.current?.readyState === WebSocket.OPEN) {
      socket.current.send(JSON.stringify({ type }));
    }
  }, []);

  return { connected, network, time, running, timeline, send };
}
