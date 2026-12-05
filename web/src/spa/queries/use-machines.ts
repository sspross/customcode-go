import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import type {
  Machine,
  MachineDraft,
  MachineEnrollment,
  MachineRemoval,
  OutpostUpgradePreview,
} from "@/api/types";

const machineKeys = {
  all: () => ["machines"] as const,
  upgradePreview: (machineId: number) => ["machines", machineId, "upgrade"] as const,
};

export function useMachines() {
  return useQuery<Machine[]>({
    queryKey: machineKeys.all(),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/api/machines", {});
      if (error) throw error;
      return data!;
    },
  });
}

export function useCreateMachine() {
  const queryClient = useQueryClient();
  return useMutation<MachineEnrollment, unknown, MachineDraft>({
    mutationKey: ["machines", "create"],
    mutationFn: async (payload: MachineDraft) => {
      const { data, error } = await apiClient.POST("/api/machines", {
        body: payload,
      });
      if (error) throw error;
      return data!;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: machineKeys.all() }),
  });
}

export function useMintEnrollToken() {
  return useMutation<MachineEnrollment, unknown, number>({
    mutationKey: ["machines", "enroll-token"],
    mutationFn: async (machineId: number) => {
      const { data, error } = await apiClient.POST(
        "/api/machines/{machine_id}/enroll-token",
        { params: { path: { machine_id: machineId } } },
      );
      if (error) throw error;
      return data!;
    },
  });
}

export function useEditMachine() {
  const queryClient = useQueryClient();
  return useMutation<Machine, unknown, { machineId: number; color: string }>({
    mutationKey: ["machines", "edit"],
    mutationFn: async ({ machineId, color }) => {
      const { data, error } = await apiClient.PATCH("/api/machines/{machine_id}", {
        params: { path: { machine_id: machineId } },
        body: { color },
      });
      if (error) throw error;
      return data!;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: machineKeys.all() }),
  });
}

export function useDeleteMachine() {
  const queryClient = useQueryClient();
  return useMutation<
    MachineRemoval,
    unknown,
    { machineId: number; uninstall: boolean }
  >({
    mutationKey: ["machines", "delete"],
    mutationFn: async ({ machineId, uninstall }) => {
      const { data, error } = await apiClient.DELETE("/api/machines/{machine_id}", {
        params: { path: { machine_id: machineId }, query: { uninstall } },
      });
      if (error) throw error;
      return data!;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: machineKeys.all() }),
  });
}

export function detailError(error: unknown, fallback: string): Error {
  const detail = (error as { detail?: unknown } | null)?.detail;
  return new Error(typeof detail === "string" && detail ? detail : fallback);
}

export function useUpgradeMachine() {
  return useMutation<void, Error, number>({
    mutationKey: ["machines", "upgrade"],
    mutationFn: async (machineId: number) => {
      const { error } = await apiClient.POST("/api/machines/{machine_id}/upgrade", {
        params: { path: { machine_id: machineId } },
      });
      if (error) throw detailError(error, "Could not send the upgrade.");
    },
  });
}

export function useUpgradePreview(machineId: number) {
  return useQuery<OutpostUpgradePreview>({
    queryKey: machineKeys.upgradePreview(machineId),
    queryFn: async () => {
      const { data, error } = await apiClient.GET(
        "/api/machines/{machine_id}/upgrade",
        {
          params: { path: { machine_id: machineId } },
        },
      );
      if (error) throw error;
      return data!;
    },
    staleTime: 0,
    gcTime: 0,
  });
}
