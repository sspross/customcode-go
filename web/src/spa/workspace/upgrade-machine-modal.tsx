import { useState } from "react";
import type { Machine } from "@/api/types";
import { Button } from "@/components/ui/button";
import { useUpgradeMachine, useUpgradePreview } from "@/queries/use-machines";
import { Modal } from "@/workspace/modal";

interface UpgradeMachineModalProps {
  machine: Machine;
  onClose: () => void;
  onUpgradeSent: (machine: Machine) => void;
}

function runningTerminalsText(running: number | undefined, failed: boolean): string {
  if (failed) return "Could not count the Terminals running on this Machine.";
  if (running === undefined) return "Counting the Terminals running on this Machine…";
  if (running === 0) return "No Terminal is running on this Machine.";
  if (running === 1) {
    return "1 running Terminal on this Machine ends with the restart; its pane offers Respawn.";
  }
  return `${running} running Terminals on this Machine end with the restart; their panes offer Respawn.`;
}

export function UpgradeMachineModal({
  machine,
  onClose,
  onUpgradeSent,
}: UpgradeMachineModalProps) {
  const { mutate: upgradeMachine, isPending } = useUpgradeMachine();
  const { data: preview, isError: previewFailed } = useUpgradePreview(machine.id);
  const [error, setError] = useState<string | null>(null);
  const running = preview?.running_terminals;

  const confirm = () => {
    upgradeMachine(machine.id, {
      onSuccess: () => onUpgradeSent(machine),
      onError: (err) => setError(err.message),
    });
  };

  return (
    <Modal title="Upgrade Outpost" onClose={onClose} widthClass="w-[440px]">
      <p className="text-xs leading-relaxed text-mid">
        Upgrade the Outpost on <span className="text-foreground">{machine.name}</span>?
        It downloads this server's Outpost build for that Machine, checks its SHA-256,
        restarts and reconnects.
      </p>
      <p
        className={`text-xs leading-relaxed ${running ? "text-attention" : "text-mid"}`}
        data-testid="upgrade-machine-running"
      >
        {runningTerminalsText(running, previewFailed)}
      </p>
      {error && <span className="text-[11px] text-danger">{error}</span>}
      <div className="flex items-center gap-2.5 pt-1">
        <div className="flex-1" />
        <Button variant="quiet" onClick={onClose}>
          Cancel
        </Button>
        <Button
          variant="primary"
          onClick={confirm}
          disabled={isPending || running === undefined}
          data-testid="upgrade-machine-confirm"
        >
          Upgrade
        </Button>
      </div>
    </Modal>
  );
}
