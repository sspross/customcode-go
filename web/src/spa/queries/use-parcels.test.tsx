// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useRenderParcelPdf } from "@/queries/use-parcels";

function mountRenderPdf() {
  const queryClient = new QueryClient();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return renderHook(() => useRenderParcelPdf(), { wrapper });
}

function recordSavedFiles(): string[] {
  const saved: string[] = [];
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    saved.push(`${this.download} <- ${this.href}`);
  });
  return saved;
}

const REQUEST = {
  parcelId: "p1",
  href: "/api/parcels/p1/pdf",
  downloadName: "notes.pdf",
};

beforeEach(() => {
  vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:parcel-1");
  vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("saves the rendered PDF under the Parcel's download name", async () => {
  const saved = recordSavedFiles();
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("%PDF", { status: 200 })),
  );
  const { result } = mountRenderPdf();

  await act(() => result.current.mutateAsync(REQUEST));

  expect(saved).toEqual(["notes.pdf <- blob:parcel-1"]);
});

it("fails with the server's reason and saves nothing", async () => {
  const saved = recordSavedFiles();
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => Response.json({ detail: "Too large." }, { status: 413 })),
  );
  const { result } = mountRenderPdf();

  const failure = await act(() =>
    result.current.mutateAsync(REQUEST).catch((error: Error) => error),
  );

  expect(failure).toEqual(new Error("Too large."));
  expect(saved).toEqual([]);
});
