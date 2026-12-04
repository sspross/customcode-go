import { type FormEvent, useId, useState } from "react";
import type { ConfigDirFile, MachineLocalPaths } from "@/api/types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useCreateConfigDirFile } from "@/queries/use-rucksack";
import {
  createVerdict,
  type NewFileMode,
  newSkillTemplate,
  skillCommand,
} from "@/workspace/config-dir-new";
import {
  type ConfigEntry,
  type ConfigSection,
  SECTION_LABEL,
  SECTION_TITLE,
} from "@/workspace/config-section";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { Modal } from "@/workspace/modal";

export type { NewFileMode } from "@/workspace/config-dir-new";

interface NewConfigDirFileModalProps {
  mode: NewFileMode;
  section: ConfigSection;
  files: readonly ConfigDirFile[];
  machineLocal: MachineLocalPaths;
  onClose: () => void;
  onCreated: (entry: ConfigEntry) => void;
}

export function NewConfigDirFileModal({
  mode,
  section,
  files,
  machineLocal,
  onClose,
  onCreated,
}: NewConfigDirFileModalProps) {
  const nameFieldId = useId();
  const firstFileFieldId = useId();
  const descriptionFieldId = useId();

  const [name, setName] = useState("");
  const [firstFile, setFirstFile] = useState("");
  const [description, setDescription] = useState("");
  const [submitError, setSubmitError] = useState<string | null>(null);
  const { mutateAsync: createFile, isPending } = useCreateConfigDirFile();

  const isFolder = mode === "folder";
  const verdict = createVerdict(
    { mode, name, firstFile },
    section,
    files,
    machineLocal,
  );
  const { path, skillName, asksFirstFile, problem, ready } = verdict;
  const isSkill = skillName !== null;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!ready || isPending) return;
    setSubmitError(null);
    try {
      const created = await createFile({
        section,
        path,
        text: isSkill ? newSkillTemplate(skillName, description) : "",
      });
      onCreated({ section: created.section, path: created.path });
      onClose();
    } catch (error) {
      setSubmitError(
        error instanceof Error ? error.message : "Could not create that file.",
      );
    }
  };

  return (
    <Modal
      title={isFolder ? "New folder" : "New file"}
      onClose={onClose}
      widthClass="w-[520px]"
    >
      <form className="flex flex-col gap-3.5" onSubmit={submit}>
        <p className="text-[11px] leading-relaxed text-dim">
          {isFolder ? (
            <>
              A folder exists through its files, so this creates the folder's first one.
              A folder directly under <code className="text-mid">skills/</code> is a
              skill: it gets a <code className="text-mid">SKILL.md</code>, and its name
              becomes the “/” command Claude Code offers.
            </>
          ) : (
            <>
              A path relative to the Config Dir's root, like{" "}
              <code className="text-mid">CLAUDE.md</code> or{" "}
              <code className="text-mid">hooks/on-start.sh</code>. It starts empty and
              opens in the editor; saving it reaches every connected Machine.
            </>
          )}{" "}
          It lands in{" "}
          <span
            className="text-mid"
            data-testid="config-dir-new-section"
            title={SECTION_TITLE[section]}
          >
            {SECTION_LABEL[section]}
          </span>
          , the column it was added from.
        </p>

        <label className="flex flex-col gap-1" htmlFor={nameFieldId}>
          <span className="text-[10px] uppercase tracking-[.08em] text-faint">
            {isFolder ? "folder path" : "path"}
          </span>
          <Input
            id={nameFieldId}
            value={name}
            error={problem !== null && !verdict.firstFileProblem}
            placeholder={isFolder ? "skills/my-skill" : "notes/reading-list.md"}
            autoFocus
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            data-testid="config-dir-new-name"
            onChange={(event) => setName(event.target.value)}
          />
          {isSkill && problem === null && (
            <span
              className="text-[11px] text-dim"
              data-testid="config-dir-new-skill-preview"
            >
              <code className="text-mid">{path}</code> · answers to{" "}
              <code className="text-mid">{skillCommand(skillName)}</code>
            </span>
          )}
        </label>

        {asksFirstFile && (
          <label className="flex flex-col gap-1" htmlFor={firstFileFieldId}>
            <span className="text-[10px] uppercase tracking-[.08em] text-faint">
              first file
            </span>
            <Input
              id={firstFileFieldId}
              value={firstFile}
              error={verdict.firstFileProblem}
              placeholder="notes.md"
              spellCheck={false}
              autoCapitalize="off"
              autoCorrect="off"
              data-testid="config-dir-new-first-file"
              onChange={(event) => setFirstFile(event.target.value)}
            />
          </label>
        )}

        {problem && (
          <span className="text-[11px] text-danger" data-testid="config-dir-new-error">
            {problem}
          </span>
        )}

        {isSkill && (
          <label className="flex flex-col gap-1" htmlFor={descriptionFieldId}>
            <span className="text-[10px] uppercase tracking-[.08em] text-faint">
              description (optional)
            </span>
            <Input
              id={descriptionFieldId}
              value={description}
              placeholder="Use when the user asks about…"
              data-testid="config-dir-new-description"
              onChange={(event) => setDescription(event.target.value)}
            />
            <span className="text-[11px] leading-relaxed text-dim">
              Claude Code reads this to decide when to reach for the skill. It goes into
              the file's frontmatter, which you can edit like anything else.
            </span>
          </label>
        )}

        {submitError && (
          <span
            className="text-[11px] text-danger"
            data-testid="config-dir-new-submit-error"
          >
            {submitError}
          </span>
        )}

        <div className="flex items-center justify-end gap-2">
          <Button variant="quiet" type="button" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            type="submit"
            data-testid="config-dir-new-submit"
            disabled={!ready || isPending}
          >
            {isPending ? (
              <MarkSpinner />
            ) : isSkill ? (
              "Create skill"
            ) : isFolder ? (
              "Create folder"
            ) : (
              "Create file"
            )}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
