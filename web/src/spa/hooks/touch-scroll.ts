export function linesForDrag(dyPx: number, cellHeightPx: number): number {
  if (cellHeightPx <= 0) return 0;
  return withoutNegativeZero(Math.trunc(-dyPx / cellHeightPx));
}

function withoutNegativeZero(value: number): number {
  return value + 0;
}

export interface TouchSample {
  tMs: number;
  y: number;
}

export const FLING_VELOCITY_WINDOW_MS = 100;

export const FLING_MIN_VELOCITY_PX_PER_MS = 0.05;

export const FLING_FRICTION_RETAINED_PER_FRAME = 0.95;
export const FLING_FRICTION_FRAME_MS = 16;

export function velocityFromSamples(
  samples: readonly TouchSample[],
  windowMs: number,
): number {
  if (samples.length < 2) return 0;
  const last = samples[samples.length - 1];
  let oldest = last;
  for (let i = samples.length - 2; i >= 0; i--) {
    if (last.tMs - samples[i].tMs > windowMs) break;
    oldest = samples[i];
  }
  const dtMs = last.tMs - oldest.tMs;
  if (dtMs <= 0) return 0;
  return (last.y - oldest.y) / dtMs;
}

export interface FlingFrame {
  distancePx: number;
  velocityPxPerMs: number;
}

export function flingStep(velocityPxPerMs: number, dtMs: number): FlingFrame {
  const distancePx = velocityPxPerMs * dtMs;
  const decay = FLING_FRICTION_RETAINED_PER_FRAME ** (dtMs / FLING_FRICTION_FRAME_MS);
  return { distancePx, velocityPxPerMs: velocityPxPerMs * decay };
}
