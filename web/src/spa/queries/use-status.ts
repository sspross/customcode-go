import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import type { StatusResult } from "@/api/types";
import { settlePendingDrops } from "@/queries/pending-drops";

const statusKeys = {
  all: (repoProjectId: number | null) => ["status", repoProjectId] as const,
};

const POLL_INTERVAL_MS = 1500;

export function useStatus(repoProjectId: number | null = null) {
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
      return data!;
    },
    refetchInterval: POLL_INTERVAL_MS,
    refetchIntervalInBackground: true,
    placeholderData: keepPreviousData,
  });
}
