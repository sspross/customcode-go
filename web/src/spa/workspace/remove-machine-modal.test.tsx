// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Machine, MachineRemoval } from "@/api/types";
import { RemoveMachineModal } from "@/workspace/remove-machine-modal";

const mocks = vi.hoisted(() => ({ remove: vi.fn() }));

vi.mock("@/queries/use-machines", () => ({
  useDeleteMachine: () => ({ mutate: mocks.remove, isPending: false }),
}));

const UNINSTALL_COMMAND = "~/.customcode/outpost/outpost uninstall";
const laptop = { id: 7, name: "laptop", projects_count: 0 } as Machine;

function open({ connected }: { connected: boolean }) {
  const onRemoved = vi.fn();
  const onClose = vi.fn();
  render(
    <RemoveMachineModal
      machine={laptop}
      connected={connected}
      onClose={onClose}
      onRemoved={onRemoved}
    />,
  );
  return { onRemoved, onClose };
}

function serverAnswers(removal: MachineRemoval) {
  mocks.remove.mockImplementation(
    (_request: unknown, options: { onSuccess: (removal: MachineRemoval) => void }) =>
      options.onSuccess(removal),
  );
}

const uninstallCheckbox = () =>
  screen.queryByTestId("remove-machine-uninstall") as HTMLInputElement | null;
const confirm = () => fireEvent.click(screen.getByTestId("remove-machine-confirm"));
const shownCommand = () => screen.queryByTestId("remove-machine-uninstall-command");

beforeEach(() => {
  mocks.remove.mockReset();
});
afterEach(cleanup);

describe("removing a connected Machine", () => {
  it("offers to uninstall the Outpost too, checked by default", () => {
    open({ connected: true });
    expect(uninstallCheckbox()?.checked).toBe(true);
    expect(uninstallCheckbox()?.getAttribute("aria-label")).toBe(
      "Also uninstall the Outpost on this Machine",
    );
  });

  it("asks for the uninstall and says the Outpost is uninstalling once it answered", () => {
    serverAnswers({
      uninstall_sent: true,
      uninstall_acknowledged: true,
      uninstall_command: UNINSTALL_COMMAND,
    });
    const { onRemoved, onClose } = open({ connected: true });
    confirm();
    expect(mocks.remove).toHaveBeenCalledWith(
      { machineId: 7, uninstall: true },
      expect.anything(),
    );
    expect(onRemoved).toHaveBeenCalledWith(laptop);
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByTestId("remove-machine-uninstalling").textContent).toBe(
      "laptop is removed from customcode. Its Outpost answered and is uninstalling itself on that Machine. Harness logins and Projects stay.",
    );
    expect(shownCommand()).toBeNull();
    fireEvent.click(screen.getByTestId("remove-machine-done"));
    expect(onClose).toHaveBeenCalled();
  });

  it("shows the command when the Outpost did not answer the uninstall", () => {
    serverAnswers({
      uninstall_sent: true,
      uninstall_acknowledged: false,
      uninstall_command: UNINSTALL_COMMAND,
    });
    const { onClose } = open({ connected: true });
    confirm();
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByTestId("remove-machine-unanswered").textContent).toBe(
      "laptop is removed from customcode. The uninstall was sent, but its Outpost did not answer. If it is still installed there, run this on that Machine. Harness logins and Projects stay.",
    );
    expect(shownCommand()?.textContent).toContain(UNINSTALL_COMMAND);
  });

  it("only removes the row when the checkbox is cleared", () => {
    serverAnswers({
      uninstall_sent: false,
      uninstall_acknowledged: false,
      uninstall_command: UNINSTALL_COMMAND,
    });
    const { onRemoved, onClose } = open({ connected: true });
    fireEvent.click(uninstallCheckbox() as HTMLInputElement);
    confirm();
    expect(mocks.remove).toHaveBeenCalledWith(
      { machineId: 7, uninstall: false },
      expect.anything(),
    );
    expect(onRemoved).toHaveBeenCalledWith(laptop);
    expect(onClose).toHaveBeenCalled();
  });

  it("shows the command when the uninstall could not be sent after all", () => {
    serverAnswers({
      uninstall_sent: false,
      uninstall_acknowledged: false,
      uninstall_command: UNINSTALL_COMMAND,
    });
    const { onRemoved, onClose } = open({ connected: true });
    confirm();
    expect(onRemoved).toHaveBeenCalledWith(laptop);
    expect(onClose).not.toHaveBeenCalled();
    expect(shownCommand()?.textContent).toContain(UNINSTALL_COMMAND);
  });
});

describe("removing a disconnected Machine", () => {
  it("offers no checkbox and says the command comes after the removal", () => {
    open({ connected: false });
    expect(uninstallCheckbox()).toBeNull();
    expect(screen.getByTestId("remove-machine-disconnected").textContent).toBe(
      "Its Outpost is not connected, so it cannot be uninstalled from here. After the removal this dialog shows the command to run on that Machine.",
    );
  });

  it("removes the row, then shows the command to run there later", () => {
    serverAnswers({
      uninstall_sent: false,
      uninstall_acknowledged: false,
      uninstall_command: UNINSTALL_COMMAND,
    });
    const { onRemoved, onClose } = open({ connected: false });
    expect(shownCommand()).toBeNull();
    confirm();
    expect(mocks.remove).toHaveBeenCalledWith(
      { machineId: 7, uninstall: false },
      expect.anything(),
    );
    expect(onRemoved).toHaveBeenCalledWith(laptop);
    expect(onClose).not.toHaveBeenCalled();
    expect(shownCommand()?.textContent).toContain(UNINSTALL_COMMAND);
    expect(screen.queryByTestId("remove-machine-confirm")).toBeNull();
    fireEvent.click(screen.getByTestId("remove-machine-done"));
    expect(onClose).toHaveBeenCalled();
  });
});

describe("a refused removal", () => {
  it("shows why the server refused and keeps the dialog", () => {
    mocks.remove.mockImplementation(
      (_request: unknown, options: { onError: (error: unknown) => void }) =>
        options.onError({ detail: "Machine 'laptop' still has 1 Project(s)." }),
    );
    const { onRemoved } = open({ connected: true });
    confirm();
    expect(screen.getByText("Machine 'laptop' still has 1 Project(s).")).toBeTruthy();
    expect(onRemoved).not.toHaveBeenCalled();
  });
});
