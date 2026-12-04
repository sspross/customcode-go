import { useState } from "react";
import type { Machine } from "@/api/types";
import { Button } from "@/components/ui/button";
import { useDeleteMachine } from "@/queries/use-machines";
import { Modal } from "@/workspace/modal";

interface RemoveMachineModalProps {
  machine: Machine;
  onClose: () => void;
  onRemoved: (machine: Machine) => void;
}

function detailOf(error: unknown, fallback: string): string {
  const detail = (error as { detail?: unknown } | null)?.detail;
  if (typeof detail === "string" && detail) return detail;
  return fallback;
}

export function RemoveMachineModal({
  machine,
  onClose,
  onRemoved,
}: RemoveMachineModalProps) {
  const { mutate: deleteMachine, isPending } = useDeleteMachine();
  const [error, setError] = useState<string | null>(null);

  const confirm = () => {
    deleteMachine(machine.id, {
      onSuccess: () => onRemoved(machine),
      onError: (err) =>
        setError(detailOf(err, "Could not remove the Machine — try again.")),
    });
  };

  return (
    <Modal title="Remove Machine" onClose={onClose} widthClass="w-[440px]">
      <p className="text-xs leading-relaxed text-mid">
        Remove <span className="text-foreground">{machine.name}</span> from customcode?
        Its Outpost, if one still runs on the host, is orphaned and can never reconnect.
        Nothing on the host is touched.
        {machine.projects_count > 0 && (
          <span className="text-attention">
            {" "}
            {machine.projects_count} Project(s) still point at it — the server will
            refuse until they are moved or removed.
          </span>
        )}
      </p>
      {error && <span className="text-[11px] text-danger">{error}</span>}
      <div className="flex items-center gap-2.5 pt-1">
        <div className="flex-1" />
        <Button variant="quiet" onClick={onClose}>
          Cancel
        </Button>
        <Button variant="danger" onClick={confirm} disabled={isPending}>
          Remove Machine
        </Button>
      </div>
    </Modal>
  );
}
