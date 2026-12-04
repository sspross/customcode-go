import { useMutation, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import { detailError } from "@/queries/use-machines";

export function useRefreshRepoStatus() {
  const queryClient = useQueryClient();
  return useMutation<void, Error, number>({
    mutationKey: ["repo-status", "refresh"],
    mutationFn: async (projectId: number) => {
      const { error } = await apiClient.POST(
        "/api/projects/{project_id}/repo-status/refresh",
        { params: { path: { project_id: projectId } } },
      );
      if (error) throw detailError(error, "Could not refresh the repo status.");
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["status"] }),
  });
}
