import { useMemo, useState } from "react";
import type { EnvItem, EnvItemDraft, Project } from "@/api/types";
import { IconButton } from "@/components/ui/icon-button";
import {
  useCreateEnvVariable,
  useDeleteEnvItem,
  useSetEnvVariableProjects,
  useUpdateEnvItem,
} from "@/queries/use-rucksack";
import {
  DRAFT_ROW,
  EnvironmentTable,
  type SelectedRow,
} from "@/workspace/environment-table";
import { EyeIcon, EyeOffIcon } from "@/workspace/icons";
import { envErrorMessage } from "@/workspace/rucksack-editor";
import { noMatchMessage } from "@/workspace/rucksack-layout";
import {
  envCellKey,
  filterVariables,
  nextProjectIds,
} from "@/workspace/rucksack-matrix";

export interface EnvironmentZoneProps {
  variables: EnvItem[];
  projects: Project[];
  filter: string;
}

export function EnvironmentZone({ variables, projects, filter }: EnvironmentZoneProps) {
  const { mutateAsync: createVariable } = useCreateEnvVariable();
  const { mutateAsync: updateVariable } = useUpdateEnvItem();
  const { mutateAsync: deleteVariable } = useDeleteEnvItem();
  const { mutate: setProjects } = useSetEnvVariableProjects();

  const [selected, setSelected] = useState<SelectedRow>(null);
  const [revealed, setRevealed] = useState(false);
  const [toggleError, setToggleError] = useState<string | null>(null);
  const [pendingCells, setPendingCells] = useState<ReadonlySet<string>>(new Set());

  const shown = useMemo(() => filterVariables(variables, filter), [variables, filter]);
  const query = filter.trim();

  const toggleCell = (envId: number, projectId: number, next: boolean) => {
    const variable = variables.find((row) => row.id === envId);
    if (!variable) return;
    setToggleError(null);
    const key = envCellKey(envId, projectId);
    setPendingCells((prev) => new Set(prev).add(key));
    setProjects(
      { envId, reach: nextProjectIds(variable, projectId, next) },
      {
        onError: (failure) =>
          setToggleError(envErrorMessage(failure, "Could not save that change.")),
        onSettled: () =>
          setPendingCells((prev) => {
            const rest = new Set(prev);
            rest.delete(key);
            return rest;
          }),
      },
    );
  };

  const saveRow = (variable: EnvItem | null, draft: EnvItemDraft) =>
    variable == null
      ? createVariable(draft)
      : updateVariable({ id: variable.id, draft });

  return (
    <aside
      data-testid="rucksack-environment"
      className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background"
    >
      <div className="flex h-[34px] flex-none items-center gap-2.5 border-b border-edge bg-panel px-[22px]">
        <span className="min-w-0 flex-1 truncate text-[10px] tracking-[.08em] text-mid uppercase">
          variables
        </span>
        <IconButton
          title={revealed ? "Hide values" : "Reveal values"}
          testId="env-reveal"
          onClick={() => setRevealed(!revealed)}
        >
          {revealed ? <EyeIcon /> : <EyeOffIcon />}
        </IconButton>
        <IconButton
          title="New variable"
          testId="env-new-variable"
          onClick={() => setSelected(DRAFT_ROW)}
          className="text-[14px]"
        >
          +
        </IconButton>
      </div>

      <EnvironmentTable
        variables={shown}
        projects={projects}
        revealed={revealed}
        selected={selected}
        onSelect={setSelected}
        onToggleCell={toggleCell}
        pendingCells={pendingCells}
        onSave={saveRow}
        onDelete={deleteVariable}
      />

      {query !== "" && shown.length === 0 && (
        <p
          className="flex-none border-t border-border px-[22px] py-2 text-[11px] text-dim"
          data-testid="rucksack-no-match"
        >
          {noMatchMessage(query)}
        </p>
      )}
      {toggleError && (
        <p
          className="flex-none border-t border-border px-[22px] py-2 text-[11px] text-danger"
          data-testid="rucksack-save-error"
        >
          {toggleError}
        </p>
      )}
    </aside>
  );
}
