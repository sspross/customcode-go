import { useIntervalCount } from "@/hooks/use-interval-count";
import { cn } from "@/lib/utils";

const CLOCKWISE_FRAMES = ["◧", "◩", "◨", "◪"] as const;
const FRAME_INTERVAL_MS = 200;

export function MarkSpinner({ className }: { className?: string }) {
  const elapsedFrames = useIntervalCount(FRAME_INTERVAL_MS);
  return (
    <output aria-label="Loading" className={cn("select-none", className)}>
      {CLOCKWISE_FRAMES[elapsedFrames % CLOCKWISE_FRAMES.length]}
    </output>
  );
}
