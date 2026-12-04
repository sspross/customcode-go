import type { DropStatus } from "@/api/types";

export const PENDING_DROP_EXPIRY_MS = 60 * 60 * 1000;

export interface PendingDropWatch {
  fileName: string;
  terminalId: number;
  showToast: (message: string) => void;
  focus: (terminalId: number) => void;
  startedAtMs?: number;
}

type PendingDrop = PendingDropWatch & { startedAtMs: number };

const pendingDrops = new Map<string, PendingDrop>();

export function watchPendingDrop(dropId: string, watch: PendingDropWatch): void {
  pendingDrops.set(dropId, { ...watch, startedAtMs: watch.startedAtMs ?? Date.now() });
}

export function settlePendingDrops(
  drops: Record<string, DropStatus> | undefined,
): void {
  const now = Date.now();
  for (const [dropId, pending] of pendingDrops) {
    const entry = drops?.[dropId];
    if (entry?.state === "landed") {
      pendingDrops.delete(dropId);
      pending.focus(pending.terminalId);
    } else if (entry?.state === "failed") {
      pendingDrops.delete(dropId);
      pending.showToast(entry.error || `Couldn't send ${pending.fileName}`);
    } else if (now - pending.startedAtMs > PENDING_DROP_EXPIRY_MS) {
      pendingDrops.delete(dropId);
    }
  }
}
