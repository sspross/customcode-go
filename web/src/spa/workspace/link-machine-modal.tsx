import { useState } from "react";
import type { Machine, Project } from "@/api/types";
import { Button } from "@/components/ui/button";
import { useLinkProjectMachine } from "@/queries/use-projects";
import { Modal } from "@/workspace/modal";

interface LinkMachineModalProps {
  project: Project;
  machines: Machine[];
  machineConnected: (machineId: number) => boolean;
  onClose: () => void;
  onLinked: (project: Project) => void;
  onAddMachine: () => void;
}

export function LinkMachineModal({
  project,
  machines,
  machineConnected,
  onClose,
  onLinked,
  onAddMachine,
}: LinkMachineModalProps) {
  const { mutate: linkProject, isPending } = useLinkProjectMachine();
  const [error, setError] = useState<string | null>(null);

  return (
    <Modal title="Link Machine" onClose={onClose} widthClass="w-[440px]">
      <p className="text-xs leading-relaxed text-mid">
        <span className="text-foreground">{project.name}</span> has no Machine
        {project.enrollment_hint && (
          <span className="text-dim"> (was: {project.enrollment_hint})</span>
        )}
        . Its Terminals will run on the Machine you pick.
      </p>
      {machines.length === 0 ? (
        <Button variant="primary" onClick={onAddMachine} className="self-start">
          Add Machine
        </Button>
      ) : (
        <div className="flex flex-col gap-1">
          {machines.map((machine) => {
            const connected = machineConnected(machine.id);
            return (
              <button
                key={machine.id}
                type="button"
                data-testid={`link-machine-${machine.id}`}
                disabled={isPending}
                onClick={() =>
                  linkProject(
                    { projectId: project.id, machineId: machine.id },
                    {
                      onSuccess: (linked) => onLinked(linked),
                      onError: () =>
                        setError("Could not link the Machine — try again."),
                    },
                  )
                }
                className="flex items-center gap-2 rounded-lg border border-edge bg-surface px-2.5 py-[7px] text-left hover:border-edge-hover hover:bg-hover disabled:opacity-60"
              >
                <span
                  className={connected ? "text-ok" : "text-absent"}
                  title={connected ? "Outpost connected" : "Outpost disconnected"}
                >
                  {connected ? "●" : "○"}
                </span>
                <span className="min-w-0 flex-1 truncate text-[11px] text-foreground">
                  {machine.name}
                </span>
                <span className="flex-none text-[11px] text-dim">link</span>
              </button>
            );
          })}
        </div>
      )}
      {error && <span className="text-[11px] text-danger">{error}</span>}
    </Modal>
  );
}
