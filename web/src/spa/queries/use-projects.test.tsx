// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { useCreateTerminal, useOpenedProject } from "@/queries/use-projects";

type OpenCall = (
  path: string,
  init: { params: { path: { project_id: number } }; signal?: AbortSignal },
) => Promise<{ data?: unknown; error?: unknown }>;

const post = vi.hoisted(() => vi.fn<OpenCall>());
vi.mock("@/api/client", () => ({ apiClient: { POST: post } }));

interface Link {
  projectId: number | null;
  machineId: number | null;
}

function serverOpensProjects() {
  const opened: string[] = [];
  post.mockImplementation(async (path, { params }) => {
    const projectId = params.path.project_id;
    opened.push(`POST ${path.replace("{project_id}", String(projectId))}`);
    return {
      data: {
        project_id: projectId,
        session_id: projectId * 10,
        terminals: [],
        layout: null,
      },
    };
  });
  return opened;
}

interface HeldOpen {
  projectId: number;
  abandoned: () => boolean;
  answerWithTerminal: (terminalId: number) => void;
}

function serverHoldsEveryOpen() {
  const held: HeldOpen[] = [];
  post.mockImplementation(
    (_path, { params, signal }) =>
      new Promise((resolve) => {
        const projectId = params.path.project_id;
        held.push({
          projectId,
          abandoned: () => signal?.aborted ?? false,
          answerWithTerminal: (terminalId) =>
            resolve({
              data: {
                project_id: projectId,
                session_id: projectId * 10,
                terminals: [],
                layout: { type: "pane", terminal_id: terminalId, minified: false },
              },
            }),
        });
      }),
  );
  return held;
}

function mountOpenedProject(initial: Link) {
  const queryClient = new QueryClient();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  const mounted = renderHook(
    ({ projectId, machineId }: Link) => useOpenedProject(projectId, machineId),
    { wrapper, initialProps: initial },
  );
  return { ...mounted, queryClient };
}

afterEach(() => {
  cleanup();
  post.mockReset();
});

it("opens the linked Project and hands back its Session", async () => {
  const opened = serverOpensProjects();

  const { result } = mountOpenedProject({ projectId: 4, machineId: 1 });

  await waitFor(() => expect(result.current.data?.session_id).toBe(40));
  expect(opened).toEqual(["POST /api/projects/4/open"]);
});

it("opens nothing while no linked Project is selected", async () => {
  const opened = serverOpensProjects();

  const { result } = mountOpenedProject({ projectId: null, machineId: null });

  await Promise.resolve();
  expect(opened).toEqual([]);
  expect(result.current.data).toBeUndefined();
  expect(result.current.isError).toBe(false);
});

it("does not open again across a render that keeps the Project and its Machine", async () => {
  const opened = serverOpensProjects();
  const { result, rerender } = mountOpenedProject({ projectId: 4, machineId: 1 });
  await waitFor(() => expect(result.current.data?.session_id).toBe(40));

  rerender({ projectId: 4, machineId: 1 });
  await Promise.resolve();

  expect(opened).toEqual(["POST /api/projects/4/open"]);
});

it("opens the other Project once the selection moves", async () => {
  const opened = serverOpensProjects();
  const { result, rerender } = mountOpenedProject({ projectId: 4, machineId: 1 });
  await waitFor(() => expect(result.current.data?.session_id).toBe(40));

  rerender({ projectId: 5, machineId: 1 });

  await waitFor(() => expect(result.current.data?.session_id).toBe(50));
  expect(opened).toEqual(["POST /api/projects/4/open", "POST /api/projects/5/open"]);
});

it("opens the Project again once it is linked to another Machine", async () => {
  const opened = serverOpensProjects();
  const { result, rerender } = mountOpenedProject({ projectId: 4, machineId: 1 });
  await waitFor(() => expect(result.current.data?.session_id).toBe(40));

  rerender({ projectId: 4, machineId: 2 });

  await waitFor(() => expect(opened).toHaveLength(2));
  expect(opened[1]).toBe("POST /api/projects/4/open");
});

it("opens a Project again when the selection returns to it", async () => {
  const opened = serverOpensProjects();
  const { result, rerender } = mountOpenedProject({ projectId: 4, machineId: 1 });
  await waitFor(() => expect(result.current.data?.session_id).toBe(40));
  rerender({ projectId: 5, machineId: 1 });
  await waitFor(() => expect(result.current.data?.session_id).toBe(50));

  rerender({ projectId: 4, machineId: 1 });

  await waitFor(() => expect(opened).toHaveLength(3));
  expect(opened[2]).toBe("POST /api/projects/4/open");
});

it("does not open again when the Project list is invalidated", async () => {
  const opened = serverOpensProjects();
  const { result, queryClient } = mountOpenedProject({ projectId: 4, machineId: 1 });
  await waitFor(() => expect(result.current.data?.session_id).toBe(40));

  await act(() => queryClient.invalidateQueries({ queryKey: ["projects"] }));

  expect(opened).toEqual(["POST /api/projects/4/open"]);
});

it("answers a return to a Project from its own open, not from the one still pending", async () => {
  const held = serverHoldsEveryOpen();
  const { result, rerender } = mountOpenedProject({ projectId: 4, machineId: 1 });
  await waitFor(() => expect(held).toHaveLength(1));
  rerender({ projectId: 5, machineId: 1 });
  await waitFor(() => expect(held).toHaveLength(2));

  rerender({ projectId: 4, machineId: 1 });
  await waitFor(() => expect(held).toHaveLength(3));
  await act(async () => held[0].answerWithTerminal(70));

  expect(held.map((open) => open.projectId)).toEqual([4, 5, 4]);
  expect(held[0].abandoned()).toBe(true);
  expect(result.current.data).toBeUndefined();

  await act(async () => held[2].answerWithTerminal(71));

  await waitFor(() =>
    expect(result.current.data?.layout).toEqual({
      type: "pane",
      terminal_id: 71,
      minified: false,
    }),
  );
  expect(held).toHaveLength(3);
});

it("reports a refused open as failed, without a retry", async () => {
  post.mockResolvedValue({ error: { detail: "gone" } });

  const { result } = mountOpenedProject({ projectId: 4, machineId: 1 });

  await waitFor(() => expect(result.current.isError).toBe(true));
  expect(post).toHaveBeenCalledOnce();
});

it("asks for the status again when the server refuses a Terminal", async () => {
  post.mockResolvedValue({
    error: { detail: "This Machine has not reported an applied Config Dir yet." },
  });
  const queryClient = new QueryClient();
  let statusFetches = 0;
  await queryClient.fetchQuery({
    queryKey: ["status", null],
    queryFn: () => ++statusFetches,
  });
  const invalidated = vi.spyOn(queryClient, "invalidateQueries");
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(() => useCreateTerminal(10), { wrapper });

  const refusals: string[] = [];
  act(() => {
    result.current.mutate(undefined, {
      onError: (error) => refusals.push(error.message),
    });
  });

  await waitFor(() =>
    expect(refusals).toEqual([
      "This Machine has not reported an applied Config Dir yet.",
    ]),
  );
  expect(invalidated).toHaveBeenCalledWith({ queryKey: ["status"] });
});
