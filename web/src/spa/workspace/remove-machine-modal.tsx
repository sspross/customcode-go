import { useState } from "react";
import type { Machine } from "@/api/types";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { CommandRow } from "@/components/ui/command-row";
import { useDeleteMachine } from "@/queries/use-machines";
import { Modal } from "@/workspace/modal";

interface RemoveMachineModalProps {
  machine: Machine;
  connected: boolean;
  onClose: () => void;
  onRemoved: (machine: Machine) => void;
}

const UNINSTALL_LABEL = "Also uninstall the Outpost on this Machine";

function detailOf(error: unknown, fallback: string): string {
  const detail = (error as { detail?: unknown } | null)?.detail;
  if (typeof detail === "string" && detail) return detail;
  return fallback;
}

export function RemoveMachineModal({
  machine,
  connected,
  onClose,
  onRemoved,
}: RemoveMachineModalProps) {
  const { mutate: deleteMachine, isPending } = useDeleteMachine();
  const [error, setError] = useState<string | null>(null);
  const [uninstallToo, setUninstallToo] = useState(true);
  const [commandToRunThere, setCommandToRunThere] = useState<string | null>(null);

  const confirm = () => {
    const uninstall = connected && uninstallToo;
    deleteMachine(
      { machineId: machine.id, uninstall },
      {
        onSuccess: (removal) => {
          onRemoved(machine);
          const outpostWasLeftOnPurpose = connected && !uninstall;
          if (removal.uninstall_sent || outpostWasLeftOnPurpose) {
            onClose();
            return;
          }
          setCommandToRunThere(removal.uninstall_command);
        },
        onError: (err) =>
          setError(detailOf(err, "Could not remove the Machine — try again.")),
      },
    );
  };

  if (commandToRunThere !== null) {
    return (
      <Modal title="Machine removed" onClose={onClose} widthClass="w-[440px]">
        <p className="text-xs leading-relaxed text-mid">
          <span className="text-foreground">{machine.name}</span> is removed from
          customcode. Its Outpost could not be reached, so it is still installed there
          and can no longer connect. To uninstall it, run this on that Machine. Harness
          logins and Projects stay.
        </p>
        <div data-testid="remove-machine-uninstall-command">
          <CommandRow command={commandToRunThere} />
        </div>
        <div className="flex items-center gap-2.5 pt-1">
          <div className="flex-1" />
          <Button variant="primary" onClick={onClose} data-testid="remove-machine-done">
            Done
          </Button>
        </div>
      </Modal>
    );
  }

  return (
    <Modal title="Remove Machine" onClose={onClose} widthClass="w-[440px]">
      <p className="text-xs leading-relaxed text-mid">
        Remove <span className="text-foreground">{machine.name}</span> from customcode?
        Its Outpost can never connect again.
        {machine.projects_count > 0 && (
          <span className="text-attention">
            {" "}
            {machine.projects_count} Project(s) still point at it — the server will
            refuse until they are moved or removed.
          </span>
        )}
      </p>
      {connected ? (
        <Checkbox
          checked={uninstallToo}
          onChange={setUninstallToo}
          label={UNINSTALL_LABEL}
          title="Removes the service, the Outpost and the applied Config Dirs there. Harness logins and Projects stay."
          testId="remove-machine-uninstall"
          className="self-start"
        >
          <span className="text-xs text-foreground">{UNINSTALL_LABEL}</span>
        </Checkbox>
      ) : (
        <p
          className="text-xs leading-relaxed text-mid"
          data-testid="remove-machine-disconnected"
        >
          Its Outpost is not connected, so it cannot be uninstalled from here. After the
          removal this dialog shows the command to run on that Machine.
        </p>
      )}
      {error && <span className="text-[11px] text-danger">{error}</span>}
      <div className="flex items-center gap-2.5 pt-1">
        <div className="flex-1" />
        <Button variant="quiet" onClick={onClose}>
          Cancel
        </Button>
        <Button
          variant="danger"
          onClick={confirm}
          disabled={isPending}
          data-testid="remove-machine-confirm"
        >
          Remove Machine
        </Button>
      </div>
    </Modal>
  );
}
