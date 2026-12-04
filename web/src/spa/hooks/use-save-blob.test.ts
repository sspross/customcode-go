// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useSaveBlob } from "@/hooks/use-save-blob";

interface Download {
  href: string;
  downloadName: string;
}

function recordDownloads(): Download[] {
  const downloads: Download[] = [];
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    downloads.push({ href: this.href, downloadName: this.download });
  });
  return downloads;
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:parcel-1");
  vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it("downloads the blob under the given name", () => {
  const downloads = recordDownloads();
  const blob = new Blob(["%PDF"]);
  const { result } = renderHook(() => useSaveBlob());

  result.current(blob, "report.pdf");

  expect(URL.createObjectURL).toHaveBeenCalledExactlyOnceWith(blob);
  expect(downloads).toEqual([{ href: "blob:parcel-1", downloadName: "report.pdf" }]);
});

it("keeps the object url until the download has started, then revokes it", () => {
  recordDownloads();
  const { result } = renderHook(() => useSaveBlob());

  result.current(new Blob(["%PDF"]), "report.pdf");
  expect(URL.revokeObjectURL).not.toHaveBeenCalled();
  vi.runAllTimers();

  expect(URL.revokeObjectURL).toHaveBeenCalledExactlyOnceWith("blob:parcel-1");
});

it("returns the same function on every render", () => {
  const { result, rerender } = renderHook(() => useSaveBlob());
  const first = result.current;

  rerender();

  expect(result.current).toBe(first);
});
