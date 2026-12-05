import type { Project } from "@/api/types";
import { useSpawnPreview } from "@/queries/use-projects";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { Modal } from "@/workspace/modal";
import { Row } from "@/workspace/rows";

export function SpawnInfoModal({
  project,
  onClose,
}: {
  project: Project;
  onClose: () => void;
}) {
  const { data, isError } = useSpawnPreview(project.id);
  return (
    <Modal title="New Terminal" onClose={onClose} widthClass="w-[560px]">
      <p className="text-[11px] leading-relaxed text-dim">
        Opening a Terminal on {project.name} sends its Machine's Outpost exactly this
        spawn message:
      </p>
      {isError ? (
        <span className="text-[11px] text-danger">Could not load the preview.</span>
      ) : data == null ? (
        <MarkSpinner className="text-[13px] text-dim" />
      ) : (
        <div className="flex flex-col gap-[7px]" data-testid="spawn-preview">
          <Row label="dir">{data.dir}</Row>
          <Row label="shell">{data.shell}</Row>
          {Object.entries(data.env).map(([key, value]) => (
            <Row key={key} label={`env · ${key}`}>
              {value}
            </Row>
          ))}
        </div>
      )}
    </Modal>
  );
}
