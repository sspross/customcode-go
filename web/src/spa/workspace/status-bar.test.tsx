// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StatusBar } from "@/workspace/status-bar";

beforeEach(() => {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: false,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("pads the mobile bar for the home indicator while the keyboard is closed", () => {
  render(<StatusBar isMobile sidebarView="split" onSidebarViewChange={() => {}} />);

  expect(screen.getByTestId("mobile-status-bar").style.paddingBottom).toContain(
    "--safe-area-bottom",
  );
});

it("drops the home-indicator padding while the keyboard covers it", () => {
  render(
    <StatusBar
      isMobile
      keyboardOpen
      sidebarView="split"
      onSidebarViewChange={() => {}}
    />,
  );

  expect(screen.getByTestId("mobile-status-bar").style.paddingBottom).toBe("5px");
});

it("leaves the customcode identity out of the desktop status bar", () => {
  const { container } = render(
    <StatusBar version="abc1234" sidebarView="split" onSidebarViewChange={() => {}} />,
  );

  expect(container.textContent).not.toContain("customcode");
  expect(container.textContent).not.toContain("abc1234");
});

it("leaves the customcode identity out of the mobile status bar", () => {
  render(
    <StatusBar
      isMobile
      version="abc1234"
      sidebarView="split"
      onSidebarViewChange={() => {}}
    />,
  );

  const bar = screen.getByTestId("mobile-status-bar");
  expect(bar.textContent).not.toContain("customcode");
  expect(bar.textContent).not.toContain("abc1234");
});

it("shows the Sidebar view switch on desktop with the current view selected", () => {
  render(<StatusBar sidebarView="split" onSidebarViewChange={() => {}} />);

  expect(screen.getByRole("tablist", { name: "Sidebar view" })).toBeTruthy();
  expect(screen.getByRole("tab", { name: /Split/ }).getAttribute("aria-selected")).toBe(
    "true",
  );
  expect(
    screen.getByRole("tab", { name: /By Machine/ }).getAttribute("aria-selected"),
  ).toBe("false");
});

it("leaves the Sidebar view switch to the drawer on mobile", () => {
  render(
    <StatusBar isMobile sidebarView="by-machine" onSidebarViewChange={() => {}} />,
  );

  expect(screen.queryByRole("tablist", { name: "Sidebar view" })).toBeNull();
});

it("reports the other view when it is clicked", () => {
  const onSidebarViewChange = vi.fn();
  render(<StatusBar sidebarView="split" onSidebarViewChange={onSidebarViewChange} />);

  fireEvent.click(screen.getByRole("tab", { name: /By Machine/ }));

  expect(onSidebarViewChange).toHaveBeenCalledWith("by-machine");
});
