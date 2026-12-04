// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { watchPendingDrop } from "@/queries/pending-drops";
import { useStatus } from "@/queries/use-status";

const get = vi.hoisted(() => vi.fn());
vi.mock("@/api/client", () => ({ apiClient: { GET: get } }));

function serverReportsDrops(drops: Record<string, unknown>) {
  get.mockResolvedValue({
    data: {
      projects: [],
      machines: {},
      terminals: {},
      os_updates: {},
      parcels: {},
      drops,
    },
  });
}

function mountStatusPoll() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return renderHook(() => useStatus(), { wrapper });
}

afterEach(() => {
  cleanup();
  get.mockReset();
});

it("refocuses the Terminal of a drop the poll reports as landed", async () => {
  const focus = vi.fn();
  const showToast = vi.fn();
  watchPendingDrop("poll-landed", {
    fileName: "a.png",
    terminalId: 7,
    focus,
    showToast,
  });
  serverReportsDrops({
    "poll-landed": { state: "landed", terminal_id: 7, path: "/p", error: "" },
  });

  const { result } = mountStatusPoll();

  await waitFor(() => expect(result.current.data).toBeDefined());
  expect(focus).toHaveBeenCalledExactlyOnceWith(7);
  expect(showToast).not.toHaveBeenCalled();
});

it("toasts the reason of a drop the poll reports as failed", async () => {
  const focus = vi.fn();
  const showToast = vi.fn();
  watchPendingDrop("poll-failed", {
    fileName: "b.png",
    terminalId: 3,
    focus,
    showToast,
  });
  serverReportsDrops({
    "poll-failed": { state: "failed", terminal_id: 3, path: "", error: "disk full" },
  });

  const { result } = mountStatusPoll();

  await waitFor(() => expect(result.current.data).toBeDefined());
  expect(showToast).toHaveBeenCalledExactlyOnceWith("disk full");
  expect(focus).not.toHaveBeenCalled();
});
