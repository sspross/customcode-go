// @vitest-environment jsdom
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { installMatchMedia } from "@/hooks/media-query-fixture";
import { useResolvedTheme } from "@/hooks/use-resolved-theme";
import { THEME_STORAGE_KEY } from "@/workspace/theme";
import { useTheme } from "@/workspace/use-theme";

const PREFERS_DARK = "(prefers-color-scheme: dark)";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  delete document.documentElement.dataset.theme;
});

it("stamps the system preference on the document in system mode", () => {
  installMatchMedia({ [PREFERS_DARK]: true });

  const { result } = renderHook(() => useTheme());

  expect(result.current.mode).toBe("system");
  expect(result.current.resolved).toBe("dark");
  expect(document.documentElement.dataset.theme).toBe("dark");
});

it("follows the system preference live in system mode", () => {
  const media = installMatchMedia({ [PREFERS_DARK]: true });
  const { result } = renderHook(() => useTheme());

  act(() => media.set(PREFERS_DARK, false));

  expect(result.current.resolved).toBe("light");
  expect(document.documentElement.dataset.theme).toBe("light");
});

it("starts from the stored mode whatever the system prefers", () => {
  installMatchMedia({ [PREFERS_DARK]: true });
  localStorage.setItem(THEME_STORAGE_KEY, "light");

  const { result } = renderHook(() => useTheme());

  expect(result.current.mode).toBe("light");
  expect(document.documentElement.dataset.theme).toBe("light");
});

it("cycles to the next mode, persists it and restamps the document", () => {
  installMatchMedia({ [PREFERS_DARK]: true });
  const { result } = renderHook(() => useTheme());

  act(() => result.current.cycle());

  expect(result.current.mode).toBe("light");
  expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe("light");
  expect(document.documentElement.dataset.theme).toBe("light");
});

it("tells a reader of the document's theme about the change", async () => {
  installMatchMedia({ [PREFERS_DARK]: true });
  const theme = renderHook(() => useTheme());
  const reader = renderHook(() => useResolvedTheme());
  expect(reader.result.current).toBe("dark");

  await act(async () => {
    theme.result.current.cycle();
    await Promise.resolve();
  });

  expect(reader.result.current).toBe("light");
});
