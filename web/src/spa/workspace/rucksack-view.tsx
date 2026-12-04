import { useState } from "react";
import { Input } from "@/components/ui/input";
import { Segmented, type SegmentedOption } from "@/components/ui/segmented";
import { cn } from "@/lib/utils";
import { useProjects } from "@/queries/use-projects";
import { useRucksack } from "@/queries/use-rucksack";
import { ConfigDirZones } from "@/workspace/config-dir-zones";
import { EnvironmentZone } from "@/workspace/environment-zone";
import { MarkSpinner } from "@/workspace/mark-spinner";
import {
  escapeAction,
  type RucksackTab,
  useRucksackTab,
  useWorkbenchMode,
} from "@/workspace/rucksack-layout";

const TABS: readonly SegmentedOption<RucksackTab>[] = [
  {
    value: "config-dir",
    label: "config dir",
    title: "What customcode carries onto every Machine",
    testId: "rucksack-tab-config-dir",
  },
  {
    value: "environment",
    label: "environment",
    title: "Which Projects receive which env variables",
    testId: "rucksack-tab-environment",
  },
];

export function RucksackView() {
  const { data: rucksack } = useRucksack();
  const { data: projects } = useProjects();

  const [filter, setFilter] = useState("");

  const mode = useWorkbenchMode();
  const { tab, setTab } = useRucksackTab();
  const mobile = mode === "mobile";

  const tabs = (
    <Segmented
      options={TABS}
      value={tab}
      onChange={setTab}
      label="Rucksack half"
      variant="underline"
      testId="rucksack-tabs"
    />
  );

  const filterField = (
    <Input
      value={filter}
      onChange={(event) => setFilter(event.target.value)}
      placeholder="Filter…"
      aria-label="Filter the Rucksack"
      data-testid="rucksack-filter"
      data-escape-exit="view"
      className={cn(
        "h-7 py-0 text-[11px]",
        mobile ? "min-w-0 flex-1" : "w-60 flex-none",
      )}
      onKeyDown={(event) => {
        if (event.key !== "Escape") return;
        if (escapeAction(filter) === "clear-filter") {
          event.preventDefault();
          setFilter("");
        }
      }}
    />
  );

  const header = (
    <header
      data-testid="rucksack-header"
      className={cn(
        "flex flex-none flex-col border-b border-border bg-background",
        mobile ? "px-3" : "px-6",
      )}
    >
      <div className="flex items-center gap-4 pt-3">
        <h1
          className={cn(
            "truncate text-sm text-bright",
            mobile ? "flex-none" : "min-w-0 flex-1",
          )}
        >
          Rucksack
        </h1>
        {filterField}
      </div>
      <div className="flex items-end">{tabs}</div>
    </header>
  );

  if (rucksack == null || projects == null) {
    return (
      <div
        data-testid="rucksack-view"
        className="flex min-h-0 flex-1 flex-col overflow-hidden"
      >
        {header}
        <div className="flex min-h-0 flex-1 items-center justify-center">
          <MarkSpinner className="text-[13px] text-dim" />
        </div>
      </div>
    );
  }

  return (
    <div
      data-testid="rucksack-view"
      data-layout={mode}
      data-tab={tab}
      className="flex min-h-0 flex-1 flex-col overflow-hidden"
    >
      {header}

      <div className="flex min-h-0 min-w-0 flex-1">
        <div
          className={cn(
            "flex min-h-0 min-w-0 flex-1",
            tab !== "config-dir" && "hidden",
          )}
        >
          <ConfigDirZones
            configDir={rucksack.config_dir}
            skillSources={rucksack.skill_sources}
            mode={mode}
            filter={filter}
          />
        </div>
        {tab === "environment" && (
          <EnvironmentZone
            variables={rucksack.env}
            projects={projects}
            filter={filter}
          />
        )}
      </div>
    </div>
  );
}
