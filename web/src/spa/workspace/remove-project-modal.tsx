import { useState } from "react";
import type { Project } from "@/api/types";
import { Button } from "@/components/ui/button";
import { useDeleteProject } from "@/queries/use-projects";
import { Modal } from "@/workspace/modal";

interface RemoveProjectModalProps {
  project: Project;
  onClose: () => void;
  onRemoved: (project: Project) => void;
}

export function RemoveProjectModal({
  project,
  onClose,
  onRemoved,
}: RemoveProjectModalProps) {
  const { mutate: deleteProject, isPending } = useDeleteProject();
  const [error, setError] = useState<string | null>(null);

  const confirm = () => {
    deleteProject(project.id, {
      onSuccess: () => onRemoved(project),
      onError: () => setError("Could not remove the Project — try again."),
    });
  };

  const where = project.machine_name
    ? `${project.machine_name} · ${project.remote_dir}`
    : project.remote_dir;

  return (
    <Modal title="Remove Project" onClose={onClose} widthClass="w-[440px]">
      <p className="text-xs leading-relaxed text-mid">
        Remove <span className="text-foreground">{project.name}</span>{" "}
        <span className="text-dim">({where})</span> from customcode? Its Session and
        Terminals close with it. Nothing on the Machine's filesystem is touched.
      </p>
      {error && <span className="text-[11px] text-danger">{error}</span>}
      <div className="flex items-center gap-2.5 pt-1">
        <div className="flex-1" />
        <Button variant="quiet" onClick={onClose}>
          Cancel
        </Button>
        <Button variant="danger" onClick={confirm} disabled={isPending}>
          Remove Project
        </Button>
      </div>
    </Modal>
  );
}
