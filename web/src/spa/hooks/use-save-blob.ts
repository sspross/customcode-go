import { useCallback } from "react";

export function useSaveBlob(): (blob: Blob, downloadName: string) => void {
  return useCallback((blob: Blob, downloadName: string) => {
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = downloadName;
    anchor.click();
    const revokeOnceTheDownloadStarted = () => URL.revokeObjectURL(url);
    window.setTimeout(revokeOnceTheDownloadStarted, 0);
  }, []);
}
