import { useEffect, useRef } from "react";

export function useReconnectingSocket(
  url: string,
  onMessage: (data: unknown) => void,
  reconnectDelayMs: number,
): void {
  const onMessageRef = useRef(onMessage);
  onMessageRef.current = onMessage;

  useEffect(() => {
    let socket: WebSocket | null = null;
    let reconnectTimer: ReturnType<typeof setTimeout> | undefined;
    let closed = false;

    const connect = () => {
      if (closed) return;
      socket = new WebSocket(url);
      socket.onmessage = (event) => onMessageRef.current(event.data);
      socket.onclose = () => {
        if (closed) return;
        reconnectTimer = setTimeout(connect, reconnectDelayMs);
      };
    };
    connect();

    return () => {
      closed = true;
      clearTimeout(reconnectTimer);
      if (socket) {
        socket.onclose = null;
        socket.onmessage = null;
        socket.close();
      }
    };
  }, [url, reconnectDelayMs]);
}
