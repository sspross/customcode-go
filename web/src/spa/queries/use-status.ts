import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import type { Machine, StatusResult } from "@/api/types";
import { settlePendingDrops } from "@/queries/pending-drops";

const statusKeys = {
  all: (repoProjectId: number | null) => ["status", repoProjectId] as const,
};

const POLL_INTERVAL_MS = 1500;
const MACHINE_LIST_KEY = ["machines"] as const;

function listsOtherMachinesThan(
  listed: Machine[] | undefined,
  polled: StatusResult["machines"],
): boolean {
  if (!listed) return false;
  return (
    listed.length !== Object.keys(polled).length ||
    listed.some((machine) => !Object.hasOwn(polled, String(machine.id)))
  );
}

export function useStatus(repoProjectId: number | null = null) {
  const queryClient = useQueryClient();
  return useQuery<StatusResult>({
    queryKey: statusKeys.all(repoProjectId),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/api/status", {
        params:
          repoProjectId != null
            ? { query: { repo_project: repoProjectId } }
            : undefined,
      });
      if (error) throw error;
      settlePendingDrops(data?.drops);
      const listed = queryClient.getQueryData<Machine[]>(MACHINE_LIST_KEY);
      if (data && listsOtherMachinesThan(listed, data.machines)) {
        void queryClient.invalidateQueries({ queryKey: MACHINE_LIST_KEY });
      }
      return data!;
    },
    refetchInterval: POLL_INTERVAL_MS,
    refetchIntervalInBackground: true,
    placeholderData: keepPreviousData,
  });
}
