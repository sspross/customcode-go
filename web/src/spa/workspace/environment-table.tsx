import { Fragment, useMemo, useState } from "react";
import type { EnvItem, EnvItemDraft, Project } from "@/api/types";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";
import {
  envErrorMessage,
  planEnvCommit,
  SECRET_PLACEHOLDER,
} from "@/workspace/rucksack-editor";
import { cellChecked, columnLabels, envCellKey } from "@/workspace/rucksack-matrix";

export const DRAFT_ROW = "draft";
export type SelectedRow = number | typeof DRAFT_ROW | null;

const FIXED_LENGTH_SECRET_MASK = "••••••••••••";

const SECRET_UNREVEALABLE = "never read back";

const FIXED_COLUMN_COUNT = 2;

const PROJECT_COLUMN_CLASS = "w-[60px] min-w-[60px] border-l border-l-border";

const NAME_COLUMN_CLASS = "w-[180px] min-w-[180px] md:w-[280px] md:min-w-[280px]";

const ROW_INSET_CLASS = "px-[22px]";

export interface EnvironmentTableProps {
  variables: EnvItem[];
  projects: Project[];
  revealed: boolean;
  selected: SelectedRow;
  onSelect: (row: SelectedRow) => void;
  onToggleCell: (envId: number, projectId: number, next: boolean) => void;
  pendingCells: ReadonlySet<string>;
  onSave: (variable: EnvItem | null, draft: EnvItemDraft) => Promise<unknown>;
  onDelete: (envId: number) => Promise<unknown>;
}

export function EnvironmentTable({
  variables,
  projects,
  revealed,
  selected,
  onSelect,
  onToggleCell,
  pendingCells,
  onSave,
  onDelete,
}: EnvironmentTableProps) {
  const [focusedProjectId, setFocusedProjectId] = useState<number | null>(null);
  const labels = useMemo(
    () => columnLabels(projects.map((project) => project.name)),
    [projects],
  );
  const columnCount = FIXED_COLUMN_COUNT + projects.length;

  return (
    <div data-testid="environment-table" className="min-h-0 flex-1 overflow-auto">
      <table
        className="w-full border-separate border-spacing-0 text-[11px]"
        onMouseLeave={() => setFocusedProjectId(null)}
      >
        <thead>
          <tr>
            <th
              onMouseEnter={() => setFocusedProjectId(null)}
              className={cn(
                "sticky top-0 left-0 z-30 border-b border-edge bg-panel py-2 text-left align-bottom text-[10px] font-normal tracking-[.08em] text-faint uppercase",
                NAME_COLUMN_CLASS,
                ROW_INSET_CLASS,
              )}
            >
              name
            </th>
            <th
              onMouseEnter={() => setFocusedProjectId(null)}
              className="sticky top-0 z-20 w-full border-b border-edge bg-panel py-2 pr-3.5 text-left align-bottom text-[10px] font-normal tracking-[.08em] text-faint uppercase"
            >
              value
            </th>
            {projects.map((project, index) => (
              <ProjectHead
                key={project.id}
                projectId={project.id}
                label={labels[index] ?? project.name}
                name={project.name}
                focused={focusedProjectId === project.id}
                onFocus={() => setFocusedProjectId(project.id)}
                first={index === 0}
              />
            ))}
          </tr>
        </thead>
        <tbody>
          {selected === DRAFT_ROW && (
            <EnvEditLine
              variable={null}
              columnCount={columnCount}
              revealed={revealed}
              onSave={onSave}
              onDelete={onDelete}
              onClose={() => onSelect(null)}
            />
          )}
          {variables.map((variable) => (
            <Fragment key={variable.id}>
              <VariableRow
                variable={variable}
                projects={projects}
                revealed={revealed}
                selected={selected === variable.id}
                focusedProjectId={focusedProjectId}
                onSelect={() => onSelect(selected === variable.id ? null : variable.id)}
                onFocusColumn={setFocusedProjectId}
                onToggleCell={onToggleCell}
                pendingCells={pendingCells}
              />
              {selected === variable.id && (
                <EnvEditLine
                  variable={variable}
                  columnCount={columnCount}
                  revealed={revealed}
                  onSave={onSave}
                  onDelete={onDelete}
                  onClose={() => onSelect(null)}
                />
              )}
            </Fragment>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ProjectHead({
  projectId,
  label,
  name,
  focused,
  onFocus,
  first,
}: {
  projectId: number;
  label: string;
  name: string;
  focused: boolean;
  onFocus: () => void;
  first: boolean;
}) {
  return (
    <th
      onMouseEnter={onFocus}
      title={name}
      data-testid={`env-column-${projectId}`}
      className={cn(
        "sticky top-0 z-20 bg-panel px-1 py-2 align-bottom text-[10px] font-normal text-faint",
        "border-b border-edge",
        PROJECT_COLUMN_CLASS,
        first && "border-l-edge",
        focused && "z-40 bg-hover text-bright",
      )}
    >
      {focused && (
        <span className="pointer-events-none absolute top-1/2 left-1/2 z-50 -translate-x-1/2 -translate-y-1/2 rounded-md border border-primary-edge bg-hover px-2 py-0.5 text-[11px] whitespace-nowrap text-bright shadow-lg">
          {name}
        </span>
      )}
      <span className="block truncate">{label}</span>
    </th>
  );
}

function VariableRow({
  variable,
  projects,
  revealed,
  selected,
  focusedProjectId,
  onSelect,
  onFocusColumn,
  onToggleCell,
  pendingCells,
}: {
  variable: EnvItem;
  projects: Project[];
  revealed: boolean;
  selected: boolean;
  focusedProjectId: number | null;
  onSelect: () => void;
  onFocusColumn: (projectId: number | null) => void;
  onToggleCell: (envId: number, projectId: number, next: boolean) => void;
  pendingCells: ReadonlySet<string>;
}) {
  return (
    <tr className={cn("group/row", selected && "bg-selected")}>
      <td
        onMouseEnter={() => onFocusColumn(null)}
        className={cn(
          "sticky left-0 z-10 h-7 border-b border-l-2 border-border border-l-transparent bg-background p-0 group-hover/row:bg-selected",
          NAME_COLUMN_CLASS,
          selected && "border-l-working bg-selected",
        )}
      >
        <button
          type="button"
          title="Edit this variable"
          data-testid={`env-row-${variable.id}`}
          onClick={onSelect}
          className={cn(
            "block w-full truncate px-5 py-1 text-left text-[11px] text-foreground",
            selected && "text-bright",
          )}
        >
          {variable.name}
        </button>
      </td>
      <td
        onMouseEnter={() => onFocusColumn(null)}
        className={cn(
          "h-7 border-b border-border pr-3.5 group-hover/row:bg-selected",
          selected && "bg-selected",
        )}
      >
        <ValueReading variable={variable} revealed={revealed} />
      </td>
      {projects.map((project, index) => (
        <td
          key={project.id}
          onMouseEnter={() => onFocusColumn(project.id)}
          className={cn(
            "h-7 border-b border-border p-0 text-center group-hover/row:bg-selected",
            PROJECT_COLUMN_CLASS,
            index === 0 && "border-l-edge",
            focusedProjectId === project.id && "bg-hover",
            selected && "bg-selected",
          )}
        >
          <div className="flex items-center justify-center">
            <Checkbox
              testId={`env-cell-${variable.id}-${project.id}`}
              checked={cellChecked(variable, project.id)}
              label={`Give ${project.name} the ${variable.name} variable`}
              title={`Give ${project.name}'s shells ${variable.name}`}
              pending={pendingCells.has(envCellKey(variable.id, project.id))}
              onChange={(next) => onToggleCell(variable.id, project.id, next)}
            />
          </div>
        </td>
      ))}
    </tr>
  );
}

function ValueReading({
  variable,
  revealed,
}: {
  variable: EnvItem;
  revealed: boolean;
}) {
  if (!variable.secret) {
    return <span className="block truncate text-mid">{variable.value}</span>;
  }
  return revealed ? (
    <span
      className="block truncate text-faint"
      title="A secret's value never leaves the server. Re-enter it to change it."
    >
      {SECRET_UNREVEALABLE}
    </span>
  ) : (
    <span className="block truncate tracking-[.12em] text-faint">
      {FIXED_LENGTH_SECRET_MASK}
    </span>
  );
}

function EnvEditLine({
  variable,
  columnCount,
  revealed,
  onSave,
  onDelete,
  onClose,
}: {
  variable: EnvItem | null;
  columnCount: number;
  revealed: boolean;
  onSave: (variable: EnvItem | null, draft: EnvItemDraft) => Promise<unknown>;
  onDelete: (envId: number) => Promise<unknown>;
  onClose: () => void;
}) {
  const [name, setName] = useState(variable?.name ?? "");
  const [value, setValue] = useState(variable?.value ?? "");
  const [secret, setSecret] = useState(variable?.secret ?? false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const save = async () => {
    setError(null);
    const plan = planEnvCommit(variable, { name: name.trim(), value, secret });
    if (!plan.commit) {
      if (plan.error) setError(plan.error);
      else onClose();
      return;
    }
    setBusy(true);
    try {
      await onSave(variable, plan.draft);
      onClose();
    } catch (failure) {
      setError(envErrorMessage(failure));
    } finally {
      setBusy(false);
    }
  };

  const remove = async (envId: number) => {
    setError(null);
    setBusy(true);
    try {
      await onDelete(envId);
      onClose();
    } catch (failure) {
      setError(envErrorMessage(failure));
    } finally {
      setBusy(false);
    }
  };

  return (
    <tr>
      <td
        colSpan={columnCount}
        data-testid="env-edit-line"
        className="border-y border-l-2 border-edge border-l-working bg-surface px-5 py-2"
      >
        <div className="flex flex-wrap items-center gap-2.5">
          <Input
            value={name}
            autoFocus
            placeholder="NAME"
            aria-label="Variable name"
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            error={Boolean(error)}
            data-testid="env-edit-name"
            onChange={(event) => setName(event.target.value)}
            className="w-[166px] flex-none py-1 md:w-[266px]"
          />
          <Input
            value={value}
            type={secret && !revealed ? "password" : "text"}
            placeholder={secret && variable?.secret ? SECRET_PLACEHOLDER : "Value"}
            aria-label="Variable value"
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            autoComplete={secret ? "new-password" : "off"}
            data-testid="env-edit-value"
            onChange={(event) => setValue(event.target.value)}
            className="min-w-[120px] flex-1 py-1"
          />
          <Checkbox
            checked={secret}
            onChange={setSecret}
            label="Secret"
            title="Store this value as a secret: masked here, never read back out of the server"
            testId="env-edit-secret"
          >
            <span className="text-[10px] tracking-[.06em] text-dim uppercase">
              secret
            </span>
          </Checkbox>
          {variable == null ? (
            <Button variant="quiet" data-testid="env-edit-cancel" onClick={onClose}>
              Cancel
            </Button>
          ) : (
            <Button
              variant="quiet"
              disabled={busy}
              data-testid="env-edit-delete"
              onClick={() => remove(variable.id)}
            >
              Delete
            </Button>
          )}
          <Button
            variant="primary"
            disabled={busy}
            data-testid="env-edit-save"
            onClick={save}
          >
            Save
          </Button>
        </div>
        {error && (
          <p className="pt-1.5 text-[11px] text-danger" data-testid="env-edit-error">
            {error}
          </p>
        )}
      </td>
    </tr>
  );
}
