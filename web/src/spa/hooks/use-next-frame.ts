import { useEffect, useState } from "react";

interface FrameQueue {
  request: (run: () => void) => void;
  cancelAll: () => void;
}

function createFrameQueue(): FrameQueue {
  const pending = new Set<number>();
  return {
    request: (run) => {
      const handle = requestAnimationFrame(() => {
        pending.delete(handle);
        run();
      });
      pending.add(handle);
    },
    cancelAll: () => {
      for (const handle of pending) cancelAnimationFrame(handle);
      pending.clear();
    },
  };
}

export function useNextFrame(): (run: () => void) => void {
  const [queue] = useState(createFrameQueue);
  useEffect(() => queue.cancelAll, [queue]);
  return queue.request;
}
