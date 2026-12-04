import { useEffect, useState } from "react";

export interface KeyedTimeouts<Key> {
  schedule: (key: Key, run: () => void, delayMs: number) => void;
  cancel: (key: Key) => void;
  cancelAll: () => void;
}

function createKeyedTimeouts<Key>(): KeyedTimeouts<Key> {
  const pending = new Map<Key, ReturnType<typeof setTimeout>>();
  const cancel = (key: Key) => {
    clearTimeout(pending.get(key));
    pending.delete(key);
  };
  return {
    schedule: (key, run, delayMs) => {
      cancel(key);
      pending.set(
        key,
        setTimeout(() => {
          pending.delete(key);
          run();
        }, delayMs),
      );
    },
    cancel,
    cancelAll: () => {
      for (const timer of pending.values()) clearTimeout(timer);
      pending.clear();
    },
  };
}

export function useKeyedTimeouts<Key>(): KeyedTimeouts<Key> {
  const [timeouts] = useState(() => createKeyedTimeouts<Key>());
  useEffect(() => timeouts.cancelAll, [timeouts]);
  return timeouts;
}
