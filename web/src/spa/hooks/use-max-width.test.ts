// @vitest-environment jsdom
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { installMatchMedia } from "@/hooks/media-query-fixture";
import { useMaxWidth } from "@/hooks/use-max-width";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("reports whether the viewport is at most the given width", () => {
  installMatchMedia({ "(max-width: 899px)": true });

  const { result } = renderHook(() => useMaxWidth(899));

  expect(result.current).toBe(true);
});

it("follows the viewport across the width", () => {
  const media = installMatchMedia({ "(max-width: 899px)": false });
  const { result } = renderHook(() => useMaxWidth(899));
  expect(result.current).toBe(false);

  act(() => media.set("(max-width: 899px)", true));

  expect(result.current).toBe(true);
});
