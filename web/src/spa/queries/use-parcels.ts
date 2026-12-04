import { useMutation, useQueryClient } from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import { csrfFetch } from "@/api/csrf";
import { useSaveBlob } from "@/hooks/use-save-blob";
import { detailError } from "@/queries/use-machines";
import type { ParcelPdfRequest } from "@/workspace/parcels";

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

const PDF_FALLBACK_REASON = "Could not render the Parcel as a PDF.";

async function pdfFailureReason(response: Response): Promise<string> {
  try {
    const body: unknown = await response.json();
    const detail = (body as { detail?: unknown } | null)?.detail;
    if (typeof detail === "string" && detail) return detail;
  } catch {}
  return PDF_FALLBACK_REASON;
}

export function useRenderParcelPdf() {
  const saveBlob = useSaveBlob();
  return useMutation<void, Error, ParcelPdfRequest>({
    mutationKey: ["parcels", "pdf"],
    mutationFn: async (request: ParcelPdfRequest) => {
      const response = await csrfFetch(request.href);
      if (!response.ok) throw new Error(await pdfFailureReason(response));
      saveBlob(await response.blob(), request.downloadName);
    },
  });
}
