import { useEffect, useState } from "react";

export function useIntervalCount(intervalMs: number): number {
  const [count, setCount] = useState(0);

  useEffect(() => {
    const timer = setInterval(() => setCount((current) => current + 1), intervalMs);
    return () => clearInterval(timer);
  }, [intervalMs]);

  return count;
}
