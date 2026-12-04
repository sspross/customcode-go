import { describe, expect, it, vi } from "vitest";
import type { DropStatus } from "@/api/types";
import {
  PENDING_DROP_EXPIRY_MS,
  settlePendingDrops,
  watchPendingDrop,
} from "@/queries/pending-drops";
import serverDropLimit from "../../../../internal/droplimit/droplimit.go?raw";

function entry(overrides: Partial<DropStatus> & Pick<DropStatus, "state">): DropStatus {
  return {
    terminal_id: 0,
    path: "",
    error: "",
    updated_at: new Date().toISOString(),
    ...overrides,
  };
}

describe("settlePendingDrops", () => {
  const ctx = () => ({ showToast: vi.fn(), focus: vi.fn() });

  it("refocuses the pane on landed (the server already typed the path)", () => {
    const c = ctx();
    watchPendingDrop("landed-1", { fileName: "a.png", terminalId: 7, ...c });
    const drops = {
      "landed-1": entry({ state: "landed", terminal_id: 7, path: "/p" }),
    };
    settlePendingDrops(drops);
    expect(c.focus).toHaveBeenCalledWith(7);
    expect(c.showToast).not.toHaveBeenCalled();
    settlePendingDrops(drops);
    expect(c.focus).toHaveBeenCalledTimes(1);
  });

  it("toasts the Outpost's real error on failed", () => {
    const c = ctx();
    watchPendingDrop("failed-1", { fileName: "b.png", terminalId: 3, ...c });
    settlePendingDrops({
      "failed-1": entry({ state: "failed", terminal_id: 3, error: "disk full" }),
    });
    expect(c.showToast).toHaveBeenCalledWith("disk full");
  });

  it("falls back to a generic line when a failure carries no error", () => {
    const c = ctx();
    watchPendingDrop("failed-2", { fileName: "c.png", terminalId: 3, ...c });
    settlePendingDrops({ "failed-2": entry({ state: "failed", terminal_id: 3 }) });
    expect(c.showToast).toHaveBeenCalledWith("Couldn't send c.png");
  });

  it("keeps watching a still-pending drop until it settles", () => {
    const c = ctx();
    watchPendingDrop("pending-1", { fileName: "d.png", terminalId: 3, ...c });
    settlePendingDrops({ "pending-1": entry({ state: "pending", terminal_id: 3 }) });
    expect(c.focus).not.toHaveBeenCalled();
    expect(c.showToast).not.toHaveBeenCalled();
    settlePendingDrops({
      "pending-1": entry({ state: "landed", terminal_id: 3, path: "/p" }),
    });
    expect(c.focus).toHaveBeenCalledWith(3);
  });

  it("expires an id that never settles, silently", () => {
    const c = ctx();
    watchPendingDrop("stale-1", {
      fileName: "e.png",
      terminalId: 3,
      startedAtMs: Date.now() - 2 * 60 * 60 * 1000,
      ...c,
    });
    settlePendingDrops({});
    expect(c.focus).not.toHaveBeenCalled();
    expect(c.showToast).not.toHaveBeenCalled();
    settlePendingDrops({
      "stale-1": entry({ state: "landed", terminal_id: 3, path: "/p" }),
    });
    expect(c.focus).not.toHaveBeenCalled();
  });
});

describe("the pending-drop expiry", () => {
  it("is the server's pending TTL, past which a pruned id can never settle", () => {
    const serverTtlSeconds = /^\s*PendingTTLSeconds\s*=\s*(\d+)$/m.exec(
      serverDropLimit,
    );
    expect(Number(serverTtlSeconds?.[1]) * 1000).toBe(PENDING_DROP_EXPIRY_MS);
  });
});
