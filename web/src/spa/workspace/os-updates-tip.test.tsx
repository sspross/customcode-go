// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { OsUpdates } from "@/api/types";
import { OsUpdatesMarker, OsUpdatesRow } from "@/workspace/machine-rows";

afterEach(cleanup);

const pendingAndReboot: OsUpdates = {
  pending_count: 3,
  reboot_required: true,
  reboot_required_packages: ["libc6"],
};

it("shows nothing for a Machine without an entry", () => {
  const { container } = render(
    <>
      <OsUpdatesRow osUpdates={undefined} />
      <OsUpdatesMarker osUpdates={undefined} />
    </>,
  );
  expect(container.textContent).toBe("");
});

it("shows the facts as a tip, with no command to copy", () => {
  render(<OsUpdatesRow osUpdates={pendingAndReboot} />);
  const tip = screen.getByTestId("machine-os-updates");
  expect(tip.textContent).toBe("3 updates pending · Reboot needed (libc6)");
  expect(tip.getAttribute("title")).toBe(
    "Counted from this Machine's last apt update. customcode does not refresh the package lists.",
  );
  expect(screen.getByText("tip")).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
  expect(document.querySelector("code")).toBeNull();
});

it("marks the Machine with the same tip", () => {
  render(<OsUpdatesMarker osUpdates={pendingAndReboot} />);
  expect(screen.getByTestId("machine-os-updates-warning").getAttribute("title")).toBe(
    "Tip: 3 updates pending · Reboot needed (libc6)",
  );
});
