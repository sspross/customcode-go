// @vitest-environment jsdom

import { renderHook } from "@testing-library/react";
import { expect, it } from "vitest";
import { useDocumentTheme } from "@/hooks/use-document-theme";

it("writes the resolved background into every theme-color tag, the light and the dark one", () => {
  document.head.innerHTML =
    '<meta name="theme-color" media="(prefers-color-scheme: light)" content="#eceff3">' +
    '<meta name="theme-color" media="(prefers-color-scheme: dark)" content="#0b0d10">';
  document.documentElement.style.setProperty("--background", "#123456");

  renderHook(() => useDocumentTheme("dark"));

  const contents = [...document.querySelectorAll('meta[name="theme-color"]')].map(
    (meta) => meta.getAttribute("content"),
  );
  expect(contents).toEqual(["#123456", "#123456"]);
});
