import { useMutation } from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import { detailError } from "@/queries/use-machines";

export function useEnableEditorTunnel() {
  return useMutation<void, Error, number>({
    mutationKey: ["machines", "editor-tunnel", "enable"],
    mutationFn: async (machineId: number) => {
      const { error } = await apiClient.POST(
        "/api/machines/{machine_id}/editor-tunnel/enable",
        { params: { path: { machine_id: machineId } } },
      );
      if (error) throw detailError(error, "Could not enable the editor tunnel.");
    },
  });
}

export function useRestartEditorTunnel() {
  return useMutation<void, Error, number>({
    mutationKey: ["machines", "editor-tunnel", "restart"],
    mutationFn: async (machineId: number) => {
      const { error } = await apiClient.POST(
        "/api/machines/{machine_id}/editor-tunnel/restart",
        { params: { path: { machine_id: machineId } } },
      );
      if (error) throw detailError(error, "Could not restart the editor tunnel.");
    },
  });
}

export function useDisableEditorTunnel() {
  return useMutation<void, Error, number>({
    mutationKey: ["machines", "editor-tunnel", "disable"],
    mutationFn: async (machineId: number) => {
      const { error } = await apiClient.POST(
        "/api/machines/{machine_id}/editor-tunnel/disable",
        { params: { path: { machine_id: machineId } } },
      );
      if (error) throw detailError(error, "Could not disable the editor tunnel.");
    },
  });
}
