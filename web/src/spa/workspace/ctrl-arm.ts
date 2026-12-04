let armed = false;
const listeners = new Set<() => void>();

function emit(): void {
  for (const listener of listeners) listener();
}

export function subscribeCtrlArmed(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function isCtrlArmed(): boolean {
  return armed;
}

export function setCtrlArmed(next: boolean): void {
  if (armed === next) return;
  armed = next;
  emit();
}

export function toggleCtrlArmed(): void {
  setCtrlArmed(!armed);
}

export function consumeCtrlArmed(): boolean {
  if (!armed) return false;
  armed = false;
  emit();
  return true;
}
