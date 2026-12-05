import { useCallback, useEffect, useRef, useState } from "react";

type TimerHandle = ReturnType<typeof setTimeout>;

export function useFlagLoweredAfterEachRaise(
  durationMs: number,
): [raised: boolean, raise: () => void] {
  const [raised, setRaised] = useState(false);
  const pendingLowerings = useRef(new Set<TimerHandle>());

  useEffect(() => {
    const pending = pendingLowerings.current;
    return () => {
      for (const lowering of pending) clearTimeout(lowering);
      pending.clear();
    };
  }, []);

  const raise = useCallback(() => {
    setRaised(true);
    const lowering = setTimeout(() => {
      pendingLowerings.current.delete(lowering);
      setRaised(false);
    }, durationMs);
    pendingLowerings.current.add(lowering);
  }, [durationMs]);

  return [raised, raise];
}
