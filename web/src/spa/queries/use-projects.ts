import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import type {
  LayoutNode,
  OpenProjectResult,
  Project,
  ProjectDraft,
  SpawnPreview,
  Terminal,
} from "@/api/types";
import { detailError } from "@/queries/use-machines";

function partialEditTheSchemaTypesAsFull(edit: {
  machine_id?: number | null;
  color?: string;
  pinned?: boolean;
}): never {
  return edit as never;
}

const projectKeys = {
  all: () => ["projects"] as const,
};

export function useProjects() {
  return useQuery<Project[]>({
    queryKey: projectKeys.all(),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/api/projects", {});
      if (error) throw error;
      return data!;
    },
  });
}

export function useCreateProject() {
  const queryClient = useQueryClient();
  return useMutation<Project, unknown, ProjectDraft>({
    mutationKey: ["projects", "create"],
    mutationFn: async (payload: ProjectDraft) => {
      const { data, error } = await apiClient.POST("/api/projects", {
        body: payload,
      });
      if (error) throw error;
      return data!;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: projectKeys.all() }),
  });
}

export function useLinkProjectMachine() {
  const queryClient = useQueryClient();
  return useMutation<Project, unknown, { projectId: number; machineId: number | null }>(
    {
      mutationKey: ["projects", "link"],
      mutationFn: async ({ projectId, machineId }) => {
        const { data, error } = await apiClient.PATCH("/api/projects/{project_id}", {
          params: { path: { project_id: projectId } },
          body: partialEditTheSchemaTypesAsFull({ machine_id: machineId }),
        });
        if (error) throw error;
        return data!;
      },
      onSuccess: () => {
        queryClient.invalidateQueries({ queryKey: projectKeys.all() });
        queryClient.invalidateQueries({ queryKey: ["machines"] });
      },
    },
  );
}

export function useEditProject() {
  const queryClient = useQueryClient();
  return useMutation<
    Project,
    unknown,
    { projectId: number; color?: string; pinned?: boolean }
  >({
    mutationKey: ["projects", "edit"],
    mutationFn: async ({ projectId, color, pinned }) => {
      const body: { color?: string; pinned?: boolean } = {};
      if (color !== undefined) body.color = color;
      if (pinned !== undefined) body.pinned = pinned;
      const { data, error } = await apiClient.PATCH("/api/projects/{project_id}", {
        params: { path: { project_id: projectId } },
        body: partialEditTheSchemaTypesAsFull(body),
      });
      if (error) throw error;
      return data!;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: projectKeys.all() }),
  });
}

export function useDeleteProject() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, number>({
    mutationKey: ["projects", "delete"],
    mutationFn: async (projectId: number) => {
      const { error } = await apiClient.DELETE("/api/projects/{project_id}", {
        params: { path: { project_id: projectId } },
      });
      if (error) throw error;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: projectKeys.all() });
      queryClient.invalidateQueries({ queryKey: ["machines"] });
    },
  });
}

export function useSpawnPreview(projectId: number | null) {
  return useQuery<SpawnPreview>({
    queryKey: ["projects", projectId, "spawn-command"],
    enabled: projectId != null,
    queryFn: async () => {
      const { data, error } = await apiClient.GET(
        "/api/projects/{project_id}/spawn-command",
        { params: { path: { project_id: projectId! } } },
      );
      if (error) throw error;
      return data!;
    },
  });
}

export function useOpenedProject(projectId: number | null, machineId: number | null) {
  return useQuery<OpenProjectResult>({
    queryKey: ["opened-project", projectId, machineId],
    queryFn: async ({ signal }) => {
      if (projectId == null) throw new Error("no Project to open");
      const { data, error } = await apiClient.POST("/api/projects/{project_id}/open", {
        params: { path: { project_id: projectId } },
        signal,
      });
      if (error) throw error;
      return data!;
    },
    enabled: projectId != null,
    retry: false,
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
}

export function useCreateTerminal(sessionId: number | null) {
  const queryClient = useQueryClient();
  return useMutation<Terminal, Error, void>({
    onError: () => queryClient.invalidateQueries({ queryKey: ["status"] }),
    mutationKey: ["sessions", sessionId, "terminals", "create"],
    mutationFn: async () => {
      if (sessionId == null) throw new Error("no Session to add a Terminal to");
      const { data, error } = await apiClient.POST(
        "/api/sessions/{session_id}/terminals",
        { params: { path: { session_id: sessionId } } },
      );
      if (error) throw detailError(error, "Could not add a Terminal.");
      return data!;
    },
  });
}

export function useDeleteTerminal() {
  return useMutation<void, unknown, number>({
    mutationKey: ["terminals", "delete"],
    mutationFn: async (terminalId: number) => {
      const { error } = await apiClient.DELETE("/api/terminals/{terminal_id}", {
        params: { path: { terminal_id: terminalId } },
      });
      if (error) throw error;
    },
  });
}

export function useSaveLayout(sessionId: number | null) {
  return useMutation<OpenProjectResult, unknown, LayoutNode>({
    mutationKey: ["sessions", sessionId, "layout", "save"],
    mutationFn: async (layout: LayoutNode) => {
      if (sessionId == null) throw new Error("no Session to save a layout for");
      const { data, error } = await apiClient.PUT("/api/sessions/{session_id}/layout", {
        params: { path: { session_id: sessionId } },
        body: { layout },
      });
      if (error) throw error;
      return data!;
    },
  });
}
