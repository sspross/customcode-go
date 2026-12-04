import { useState } from "react";
import type { Machine } from "@/api/types";
import { Button } from "@/components/ui/button";
import { useUpgradeMachine } from "@/queries/use-machines";
import { Modal } from "@/workspace/modal";

interface UpgradeMachineModalProps {
  machine: Machine;
  onClose: () => void;
  onUpgradeSent: (machine: Machine) => void;
}

export function UpgradeMachineModal({
  machine,
  onClose,
  onUpgradeSent,
}: UpgradeMachineModalProps) {
  const { mutate: upgradeMachine, isPending } = useUpgradeMachine();
  const [error, setError] = useState<string | null>(null);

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
        restarts and reconnects — shells running on the Machine end with it and their
        panes offer Respawn.
      </p>
      {error && <span className="text-[11px] text-danger">{error}</span>}
      <div className="flex items-center gap-2.5 pt-1">
        <div className="flex-1" />
        <Button variant="quiet" onClick={onClose}>
          Cancel
        </Button>
        <Button variant="primary" onClick={confirm} disabled={isPending}>
          Upgrade
        </Button>
      </div>
    </Modal>
  );
}
