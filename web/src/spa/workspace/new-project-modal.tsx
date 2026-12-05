import { type FormEvent, useId, useState } from "react";
import type { Machine, Project, ProjectDraft } from "@/api/types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";
import { useCreateProject } from "@/queries/use-projects";
import { Modal } from "@/workspace/modal";

interface NewProjectModalProps {
  machines: Machine[];
  defaultMachineId: number | null;
  onClose: () => void;
  onCreated: (project: Project) => void;
  onAddMachine: () => void;
}

type Field = "name" | "machine_id" | "remote_dir";
type Errors = Partial<Record<Field, string>>;

function errorsFromResponse(error: unknown): Errors {
  const errors: Errors = {};
  const detail = (error as { detail?: unknown })?.detail;
  if (!Array.isArray(detail)) return errors;
  const fields: Field[] = ["name", "machine_id", "remote_dir"];
  for (const item of detail) {
    const loc = (item as { loc?: unknown[] })?.loc;
    const msg = (item as { msg?: string })?.msg;
    const field = Array.isArray(loc) ? loc[loc.length - 1] : undefined;
    if (
      typeof field === "string" &&
      (fields as string[]).includes(field) &&
      typeof msg === "string"
    ) {
      errors[field as Field] = msg;
    }
  }
  return errors;
}

export function NewProjectModal({
  machines,
  defaultMachineId,
  onClose,
  onCreated,
  onAddMachine,
}: NewProjectModalProps) {
  const [name, setName] = useState("");
  const [machineId, setMachineId] = useState<number | null>(
    defaultMachineId ?? machines[0]?.id ?? null,
  );
  const [remoteDir, setRemoteDir] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const { mutate: createProject, isPending } = useCreateProject();

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const found: Errors = {};
    if (!name.trim()) found.name = "Give the Project a name.";
    if (machineId == null) found.machine_id = "Pick the Machine it runs on.";
    if (!remoteDir.trim()) found.remote_dir = "Required.";
    else if (!/^[~/]/.test(remoteDir.trim())) {
      found.remote_dir = "Must be an absolute path (or ~/…) on the Machine.";
    }
    setErrors(found);
    if (Object.keys(found).length) return;
    const payload: ProjectDraft = {
      name: name.trim(),
      machine_id: machineId,
      remote_dir: remoteDir.trim(),
    };
    createProject(payload, {
      onSuccess: onCreated,
      onError: (error) => {
        const mapped = errorsFromResponse(error);
        setErrors(
          Object.keys(mapped).length
            ? mapped
            : { name: "Could not register the Project — try again." },
        );
      },
    });
  };

  if (machines.length === 0) {
    return (
      <Modal title="New Project" onClose={onClose} widthClass="w-[440px]">
        <p className="text-xs leading-relaxed text-mid">
          A Project is a Machine plus a directory — add a Machine first.
        </p>
        <Button variant="primary" onClick={onAddMachine} className="self-start">
          Add Machine
        </Button>
      </Modal>
    );
  }

  return (
    <Modal title="New Project" onClose={onClose} widthClass="w-[440px]">
      <form onSubmit={submit} className="flex flex-col gap-3.5">
        <Field
          label="Name"
          value={name}
          onChange={setName}
          error={errors.name}
          placeholder="atlas-api"
          autoFocus
        />
        <MachineSelect
          machines={machines}
          value={machineId}
          onChange={setMachineId}
          error={errors.machine_id}
        />
        <Field
          label="Remote directory"
          value={remoteDir}
          onChange={setRemoteDir}
          error={errors.remote_dir}
          placeholder="~/src/atlas-api"
        />
        <div className="flex items-center gap-2.5 pt-1">
          <div className="flex-1" />
          <Button variant="quiet" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={isPending}>
            Add Project
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function MachineSelect({
  machines,
  value,
  onChange,
  error,
}: {
  machines: Machine[];
  value: number | null;
  onChange: (machineId: number) => void;
  error?: string;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-[5px]">
      <label htmlFor={id} className="text-[10px] uppercase tracking-[.08em] text-faint">
        Machine
      </label>
      <select
        id={id}
        value={value ?? ""}
        onChange={(event) => onChange(Number(event.target.value))}
        className={cn(
          "w-full appearance-none rounded-md border bg-well px-2 py-[7px] text-xs text-bright outline-none focus:border-primary-edge",
          error ? "border-danger/60" : "border-edge",
        )}
      >
        {machines.map((machine) => (
          <option key={machine.id} value={machine.id}>
            {machine.name}
          </option>
        ))}
      </select>
      {error && <span className="text-[11px] text-danger">{error}</span>}
    </div>
  );
}

function Field({
  label,
  value,
  onChange,
  error,
  placeholder,
  autoFocus,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  error?: string;
  placeholder?: string;
  autoFocus?: boolean;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-[5px]">
      <label htmlFor={id} className="text-[10px] uppercase tracking-[.08em] text-faint">
        {label}
      </label>
      <Input
        id={id}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        error={Boolean(error)}
        autoFocus={autoFocus}
      />
      {error && <span className="text-[11px] text-danger">{error}</span>}
    </div>
  );
}
