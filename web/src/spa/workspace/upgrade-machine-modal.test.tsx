// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Machine } from "@/api/types";
import { UpgradeMachineModal } from "@/workspace/upgrade-machine-modal";

const mocks = vi.hoisted(() => ({
  upgrade: vi.fn(),
  preview: vi.fn(),
}));

vi.mock("@/queries/use-machines", () => ({
  useUpgradeMachine: () => ({ mutate: mocks.upgrade, isPending: false }),
  useUpgradePreview: (machineId: number) => mocks.preview(machineId),
}));

const laptop = { id: 7, name: "laptop" } as Machine;

function open() {
  const onUpgradeSent = vi.fn();
  render(
    <UpgradeMachineModal
      machine={laptop}
      onClose={vi.fn()}
      onUpgradeSent={onUpgradeSent}
    />,
  );
  return { onUpgradeSent };
}

const counted = (running_terminals: number) => ({
  data: { running_terminals },
  isError: false,
});

const confirmButton = () =>
  screen.getByTestId("upgrade-machine-confirm") as HTMLButtonElement;

beforeEach(() => {
  mocks.upgrade.mockReset();
  mocks.preview.mockReset();
});

afterEach(cleanup);

describe("the upgrade confirmation", () => {
  it("asks the server for the count of that Machine", () => {
    mocks.preview.mockReturnValue(counted(0));
    open();
    expect(mocks.preview).toHaveBeenCalledWith(7);
  });

  it("names the one running Terminal that will end", () => {
    mocks.preview.mockReturnValue(counted(1));
    open();
    expect(screen.getByTestId("upgrade-machine-running").textContent).toBe(
      "1 running Terminal on this Machine ends with the restart; its pane offers Respawn.",
    );
  });

  it("names how many running Terminals will end", () => {
    mocks.preview.mockReturnValue(counted(3));
    open();
    expect(screen.getByTestId("upgrade-machine-running").textContent).toBe(
      "3 running Terminals on this Machine end with the restart; their panes offer Respawn.",
    );
  });

  it("says so when no Terminal is running", () => {
    mocks.preview.mockReturnValue(counted(0));
    open();
    expect(screen.getByTestId("upgrade-machine-running").textContent).toBe(
      "No Terminal is running on this Machine.",
    );
  });

  it("offers no confirm before the count arrived", () => {
    mocks.preview.mockReturnValue({ data: undefined, isError: false });
    open();
    expect(confirmButton().disabled).toBe(true);
    expect(screen.getByTestId("upgrade-machine-running").textContent).toBe(
      "Counting the Terminals running on this Machine…",
    );
  });

  it("offers no confirm when the count could not be read", () => {
    mocks.preview.mockReturnValue({ data: undefined, isError: true });
    open();
    expect(confirmButton().disabled).toBe(true);
    expect(screen.getByTestId("upgrade-machine-running").textContent).toBe(
      "Could not count the Terminals running on this Machine.",
    );
  });

  it("sends the upgrade for that Machine on confirm", () => {
    mocks.preview.mockReturnValue(counted(2));
    mocks.upgrade.mockImplementation(
      (_id: number, options: { onSuccess: () => void }) => options.onSuccess(),
    );
    const { onUpgradeSent } = open();
    fireEvent.click(confirmButton());
    expect(mocks.upgrade).toHaveBeenCalledWith(7, expect.anything());
    expect(onUpgradeSent).toHaveBeenCalledWith(laptop);
  });

  it("shows why the server refused", () => {
    mocks.preview.mockReturnValue(counted(0));
    mocks.upgrade.mockImplementation(
      (_id: number, options: { onError: (error: Error) => void }) =>
        options.onError(new Error("Machine 'laptop' is not connected.")),
    );
    open();
    fireEvent.click(confirmButton());
    expect(screen.getByText("Machine 'laptop' is not connected.")).toBeTruthy();
  });
});
