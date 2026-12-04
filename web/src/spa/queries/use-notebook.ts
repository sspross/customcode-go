import {
  type UseQueryResult,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import type { NotebookItem } from "@/api/types";
import { useReconnectingSocket } from "@/hooks/use-reconnecting-socket";

export type NotebookScope = "global" | number;

export function notebookKey(scope: NotebookScope) {
  return ["notebook", scope] as const;
}

export function useGlobalNotebook(): UseQueryResult<NotebookItem[]> {
  return useQuery<NotebookItem[]>({
    queryKey: notebookKey("global"),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/api/notebook", {
        params: { query: { scope: "global" } },
      });
      if (error) throw error;
      return data!;
    },
  });
}

export function useProjectNotebook(
  projectId: number | null,
): UseQueryResult<NotebookItem[]> {
  return useQuery<NotebookItem[]>({
    queryKey: notebookKey(projectId ?? -1),
    enabled: projectId != null,
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/api/notebook", {
        params: { query: { project_id: projectId } },
      });
      if (error) throw error;
      return data!;
    },
  });
}

export interface NotebookCreateInput {
  type: "todo" | "note" | "prompt";
  title: string;
  body?: string;
  scope: NotebookScope;
}

function scopeTarget(scope: NotebookScope) {
  return scope === "global" ? { scope: "global" } : { project_id: scope };
}

function createBody(input: NotebookCreateInput) {
  return {
    type: input.type,
    title: input.title,
    body: input.body ?? "",
    ...scopeTarget(input.scope),
  };
}

export function useCreateNotebookItem() {
  const queryClient = useQueryClient();
  return useMutation<NotebookItem, unknown, NotebookCreateInput>({
    mutationKey: ["notebook", "create"],
    mutationFn: async (input) => {
      const { data, error } = await apiClient.POST("/api/notebook", {
        body: createBody(input),
      });
      if (error) throw error;
      return data!;
    },
    onSuccess: (_data, input) =>
      queryClient.invalidateQueries({ queryKey: notebookKey(input.scope) }),
  });
}

export interface NotebookUpdateInput {
  id: number;
  type: "todo" | "note" | "prompt";
  title: string;
  body?: string;
  scope: NotebookScope;
}

export function useUpdateNotebookItem() {
  const queryClient = useQueryClient();
  return useMutation<NotebookItem, unknown, NotebookUpdateInput>({
    mutationKey: ["notebook", "update"],
    mutationFn: async ({ id, type, title, body }) => {
      const { data, error } = await apiClient.PUT("/api/notebook/{item_id}", {
        params: { path: { item_id: id } },
        body: { type, title, body: body ?? "" },
      });
      if (error) throw error;
      return data!;
    },
    onSuccess: (_data, input) =>
      queryClient.invalidateQueries({ queryKey: notebookKey(input.scope) }),
  });
}

export function useToggleNotebookItem() {
  const queryClient = useQueryClient();
  return useMutation<NotebookItem, unknown, { id: number; scope: NotebookScope }>({
    mutationKey: ["notebook", "toggle"],
    mutationFn: async ({ id }) => {
      const { data, error } = await apiClient.POST(
        "/api/notebook/{item_id}/toggle-done",
        { params: { path: { item_id: id } } },
      );
      if (error) throw error;
      return data!;
    },
    onSuccess: (_data, input) =>
      queryClient.invalidateQueries({ queryKey: notebookKey(input.scope) }),
  });
}

export interface NotebookReorderInput {
  todoIds: number[];
  scope: NotebookScope;
}

export function useReorderNotebookTodos() {
  const queryClient = useQueryClient();
  return useMutation<NotebookItem[], unknown, NotebookReorderInput>({
    mutationKey: ["notebook", "reorder"],
    mutationFn: async ({ todoIds, scope }) => {
      const { data, error } = await apiClient.POST("/api/notebook/reorder", {
        body: { todo_ids: todoIds, ...scopeTarget(scope) },
      });
      if (error) throw error;
      return data!;
    },
    onSettled: (_data, _error, input) =>
      queryClient.invalidateQueries({ queryKey: notebookKey(input.scope) }),
  });
}

export function useDeleteNotebookItem() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, { id: number; scope: NotebookScope }>({
    mutationKey: ["notebook", "delete"],
    mutationFn: async ({ id }) => {
      const { error } = await apiClient.DELETE("/api/notebook/{item_id}", {
        params: { path: { item_id: id } },
      });
      if (error) throw error;
    },
    onSuccess: (_data, input) =>
      queryClient.invalidateQueries({ queryKey: notebookKey(input.scope) }),
  });
}

function notebookSocketUrl(): string {
  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${window.location.host}/ws/notebook/`;
}

const NOTEBOOK_RECONNECT_DELAY_MS = 1500;

function pushedScope(data: unknown): NotebookScope | null {
  try {
    return JSON.parse(String(data)).project_id ?? "global";
  } catch {
    return null;
  }
}

export function useNotebookLivePush(): void {
  const queryClient = useQueryClient();
  useReconnectingSocket(
    notebookSocketUrl(),
    (data) => {
      const scope = pushedScope(data);
      if (scope == null) return;
      queryClient.invalidateQueries({ queryKey: notebookKey(scope) });
    },
    NOTEBOOK_RECONNECT_DELAY_MS,
  );
}
