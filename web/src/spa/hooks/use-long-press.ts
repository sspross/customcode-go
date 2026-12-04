import { useRef } from "react";
import { useKeyedTimeouts } from "@/hooks/use-keyed-timeouts";

export type PressOutcome = "press" | "long-press" | "none";

export interface LongPress {
  begin: () => void;
  release: () => PressOutcome;
  abort: () => void;
}

type PressPhase = "idle" | "pressing" | "fired";

const LONG_PRESS_TIMER = "long-press";

export function useLongPress(delayMs: number, onLongPress: () => void): LongPress {
  const timeouts = useKeyedTimeouts<typeof LONG_PRESS_TIMER>();
  const phase = useRef<PressPhase>("idle");
  const latestOnLongPress = useRef(onLongPress);
  latestOnLongPress.current = onLongPress;

  return {
    begin: () => {
      phase.current = "pressing";
      timeouts.schedule(
        LONG_PRESS_TIMER,
        () => {
          phase.current = "fired";
          latestOnLongPress.current();
        },
        delayMs,
      );
    },
    release: () => {
      timeouts.cancel(LONG_PRESS_TIMER);
      const outcome: PressOutcome =
        phase.current === "pressing"
          ? "press"
          : phase.current === "fired"
            ? "long-press"
            : "none";
      phase.current = "idle";
      return outcome;
    },
    abort: () => {
      timeouts.cancel(LONG_PRESS_TIMER);
      phase.current = "idle";
    },
  };
}
