import { useMutation, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import { detailError } from "@/queries/use-machines";

export function useDismissParcel() {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string>({
    mutationKey: ["parcels", "dismiss"],
    mutationFn: async (parcelId: string) => {
      const { error } = await apiClient.DELETE("/api/parcels/{parcel_id}", {
        params: { path: { parcel_id: parcelId } },
      });
      if (error) throw detailError(error, "Could not dismiss the Parcel.");
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: ["status"] }),
  });
}
