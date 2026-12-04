import { type ReactNode, useState } from "react";
import type { AgentState, Machine, OsUpdates, Project } from "@/api/types";
import { Button } from "@/components/ui/button";
import { IconButton } from "@/components/ui/icon-button";
import { Menu, type MenuItem } from "@/components/ui/menu";
import { usePanelWidth } from "@/hooks/use-panel-width";
import { cn } from "@/lib/utils";
import { agentStateLook } from "@/workspace/agent-state";
import {
  MachineIcon,
  NotebookIcon,
  ProjectIcon,
  RucksackIcon,
} from "@/workspace/icons";
import { OsUpdatesMarker } from "@/workspace/machine-rows";
import { ADD_A_PROJECT, ENROLL_A_MACHINE } from "@/workspace/next-action";
import { PanelResizeHandle } from "@/workspace/panel-resize";
import { groupProjectsByMachine, type SidebarView } from "@/workspace/sidebar-view";
import { SidebarViewSwitch } from "@/workspace/sidebar-view-switch";

interface SidebarProps {
  view: SidebarView;
  onViewChange: (next: SidebarView) => void;
  isMobile?: boolean;
  projects: Project[];
  machines: Machine[];
  isLoading: boolean;
  selectedProjectId: number | null;
  selectedMachineId: number | "new" | null;
  rucksackActive: boolean;
  globalNotebookActive: boolean;
  projectHasLivePty: (projectId: number) => boolean;
  projectAgentState: (projectId: number) => AgentState | undefined;
  machineConnected: (machineId: number) => boolean;
  machineOsUpdates: (machineId: number) => OsUpdates | undefined;
  onSelectProject: (projectId: number) => void;
  onNewProject: (machineId?: number) => void;
  onRequestRemove: (project: Project) => void;
  onRequestLink: (project: Project) => void;
  onAddMachine: () => void;
  onOpenRucksack: () => void;
  onOpenGlobalNotebook: () => void;
  onOpenMachine: (machine: Machine) => void;
  onRequestRemoveMachine: (machine: Machine) => void;
  onSetProjectColor: (project: Project, color: string) => void;
  onSetMachineColor: (machine: Machine, color: string) => void;
  onTogglePin: (project: Project) => void;
  drawerOpen?: boolean;
}

interface MenuState {
  items: MenuItem[];
  colorSection?: ColorSection;
  x: number;
  y: number;
}

interface ColorSection {
  current: string;
  onPick: (color: string) => void;
}

export function Sidebar({
  view,
  onViewChange,
  isMobile = false,
  projects,
  machines,
  isLoading,
  selectedProjectId,
  selectedMachineId,
  rucksackActive,
  globalNotebookActive,
  projectHasLivePty,
  projectAgentState,
  machineConnected,
  machineOsUpdates,
  onSelectProject,
  onNewProject,
  onRequestRemove,
  onRequestLink,
  onAddMachine,
  onOpenRucksack,
  onOpenGlobalNotebook,
  onOpenMachine,
  onRequestRemoveMachine,
  onSetProjectColor,
  onSetMachineColor,
  onTogglePin,
  drawerOpen = false,
}: SidebarProps) {
  const [menu, setMenu] = useState<MenuState | null>(null);
  const { width, dragging, startDrag, reset } = usePanelWidth({
    storageKey: "sidebar",
    defaultWidth: 264,
    minWidth: 200,
    maxWidth: 440,
    edge: "end",
  });

  const openProjectMenu = (project: Project, x: number, y: number) => {
    const items: MenuItem[] = [
      ...(project.machine_id == null
        ? [
            {
              label: "Link Machine…",
              onPick: () => {
                setMenu(null);
                onRequestLink(project);
              },
            },
          ]
        : []),
      {
        label: project.pinned ? "Unpin Project" : "Pin Project",
        onPick: () => {
          setMenu(null);
          onTogglePin(project);
        },
      },
      {
        label: "Remove Project…",
        danger: true,
        onPick: () => {
          setMenu(null);
          onRequestRemove(project);
        },
      },
    ];
    setMenu({
      items,
      colorSection: {
        current: project.color,
        onPick: (color) => onSetProjectColor(project, color),
      },
      x,
      y,
    });
  };

  const openMachineMenu = (machine: Machine, x: number, y: number) => {
    const items: MenuItem[] = [
      {
        label: "New Project…",
        onPick: () => {
          setMenu(null);
          onNewProject(machine.id);
        },
      },
      {
        label: "Setup & enroll…",
        onPick: () => {
          setMenu(null);
          onOpenMachine(machine);
        },
      },
      {
        label: "Remove Machine…",
        danger: true,
        onPick: () => {
          setMenu(null);
          onRequestRemoveMachine(machine);
        },
      },
    ];
    setMenu({
      items,
      colorSection: {
        current: machine.color,
        onPick: (color) => onSetMachineColor(machine, color),
      },
      x,
      y,
    });
  };

  const projectRow = (project: Project) => (
    <ProjectRow
      key={project.id}
      project={project}
      active={project.id === selectedProjectId}
      live={projectHasLivePty(project.id)}
      agentState={projectAgentState(project.id)}
      onSelect={() => onSelectProject(project.id)}
      onOpenMenu={(x, y) => openProjectMenu(project, x, y)}
    />
  );

  const machineRow = (machine: Machine) => (
    <MachineRow
      key={machine.id}
      machine={machine}
      active={machine.id === selectedMachineId}
      connected={machineConnected(machine.id)}
      osUpdates={machineOsUpdates(machine.id)}
      onOpen={() => onOpenMachine(machine)}
      onOpenMenu={(x, y) => openMachineMenu(machine, x, y)}
    />
  );

  return (
    <aside
      data-testid="sidebar"
      data-drawer="sidebar"
      data-open={drawerOpen}
      className="relative flex flex-none flex-col bg-panel"
      style={{ width }}
    >
      <div className="flex flex-1 flex-col overflow-y-auto pb-4">
        {view === "by-machine" ? (
          <ByMachineLists
            machines={machines}
            projects={projects}
            isLoading={isLoading}
            onAddMachine={onAddMachine}
            onNewProject={() => onNewProject()}
            projectRow={projectRow}
            machineRow={machineRow}
          />
        ) : (
          <SplitLists
            machines={machines}
            projects={projects}
            isLoading={isLoading}
            onAddMachine={onAddMachine}
            projectRow={projectRow}
            machineRow={machineRow}
            onNewProject={() => onNewProject()}
          />
        )}

        <div className="mt-3 flex flex-col gap-0.5 border-t border-border px-2 pt-3">
          {isMobile && (
            <SidebarViewSwitch
              view={view}
              onChange={onViewChange}
              className="mb-2"
              tabClassName="flex flex-1 justify-center py-1.5"
            />
          )}
          <RucksackRow active={rucksackActive} onOpen={onOpenRucksack} />
          <GlobalNotebookRow
            active={globalNotebookActive}
            onOpen={onOpenGlobalNotebook}
          />
        </div>
      </div>

      <PanelResizeHandle
        edge="end"
        dragging={dragging}
        onPointerDown={startDrag}
        onReset={reset}
      />

      {menu && (
        <Menu x={menu.x} y={menu.y} items={menu.items} onClose={() => setMenu(null)}>
          {menu.colorSection && (
            <ColorPicker
              current={menu.colorSection.current}
              onPick={(color) => {
                menu.colorSection?.onPick(color);
                setMenu(null);
              }}
              onPickCustom={menu.colorSection.onPick}
            />
          )}
        </Menu>
      )}
    </aside>
  );
}

interface ListsProps {
  machines: Machine[];
  projects: Project[];
  isLoading: boolean;
  onAddMachine: () => void;
  onNewProject: () => void;
  projectRow: (project: Project) => ReactNode;
  machineRow: (machine: Machine) => ReactNode;
}

function SplitLists({
  machines,
  projects,
  isLoading,
  onAddMachine,
  projectRow,
  machineRow,
  onNewProject,
}: ListsProps) {
  return (
    <>
      <SectionHeader
        label="Projects"
        add={{ title: "New Project", testId: "add-project", onClick: onNewProject }}
      />
      <RowList>
        {projects.map(projectRow)}
        <NoProjectsYet
          machines={machines}
          projects={projects}
          isLoading={isLoading}
          onNewProject={onNewProject}
        />
      </RowList>

      <MachinesHeader onAddMachine={onAddMachine} />
      <RowList>
        {machines.map(machineRow)}
        <NoMachinesYet
          machines={machines}
          isLoading={isLoading}
          onAddMachine={onAddMachine}
        />
      </RowList>
    </>
  );
}

function ByMachineLists({
  machines,
  projects,
  isLoading,
  onAddMachine,
  projectRow,
  machineRow,
  onNewProject,
}: ListsProps) {
  const { groups, noMachine } = groupProjectsByMachine(machines, projects);
  return (
    <>
      <MachinesHeader onAddMachine={onAddMachine} />
      <RowList>
        {groups.map(({ machine, projects: grouped }) => (
          <div key={machine.id} className="flex flex-col gap-0.5">
            {machineRow(machine)}
            {grouped.length > 0 && (
              <div className="flex flex-col gap-0.5 pl-3">
                {grouped.map(projectRow)}
              </div>
            )}
          </div>
        ))}
        <NoMachinesYet
          machines={machines}
          isLoading={isLoading}
          onAddMachine={onAddMachine}
        />
        <NoProjectsYet
          machines={machines}
          projects={projects}
          isLoading={isLoading}
          onNewProject={onNewProject}
        />
      </RowList>
      {noMachine.length > 0 && (
        <>
          <SectionHeader label="No Machine" />
          <RowList>{noMachine.map(projectRow)}</RowList>
        </>
      )}
    </>
  );
}

function RowList({ children }: { children: ReactNode }) {
  return <div className="flex flex-col gap-0.5 px-2 pb-1">{children}</div>;
}

interface SectionAdd {
  title: string;
  testId: string;
  onClick: () => void;
}

function SectionHeader({ label, add }: { label: string; add?: SectionAdd }) {
  return (
    <div className="mt-3.5 mb-1.5 flex items-center gap-0.5 pl-4 pr-[9px]">
      <span
        data-testid="sidebar-section-label"
        className="text-[10px] uppercase tracking-[.08em] text-faint"
      >
        {label}
      </span>
      {add && (
        <>
          <div className="flex-1" />
          <IconButton
            title={add.title}
            testId={add.testId}
            onClick={add.onClick}
            className="h-5 w-5 text-[13px]"
          >
            +
          </IconButton>
        </>
      )}
    </div>
  );
}

function MachinesHeader({ onAddMachine }: { onAddMachine: () => void }) {
  return (
    <SectionHeader
      label="Machines"
      add={{ title: "Add Machine", testId: "add-machine", onClick: onAddMachine }}
    />
  );
}

function NoMachinesYet({
  machines,
  isLoading,
  onAddMachine,
}: {
  machines: Machine[];
  isLoading: boolean;
  onAddMachine: () => void;
}) {
  if (isLoading || machines.length > 0) return null;
  return <EmptyList label={ENROLL_A_MACHINE} onClick={onAddMachine} />;
}

function NoProjectsYet({
  machines,
  projects,
  isLoading,
  onNewProject,
}: {
  machines: Machine[];
  projects: Project[];
  isLoading: boolean;
  onNewProject: () => void;
}) {
  if (isLoading || machines.length === 0 || projects.length > 0) return null;
  return <EmptyList label={ADD_A_PROJECT} onClick={onNewProject} />;
}

function ProjectRow({
  project,
  active,
  live,
  agentState,
  onSelect,
  onOpenMenu,
}: {
  project: Project;
  active: boolean;
  live: boolean;
  agentState: AgentState | undefined;
  onSelect: () => void;
  onOpenMenu: (x: number, y: number) => void;
}) {
  const unlinked = project.machine_id == null;
  const color = project.color || undefined;
  const presence = presenceLook(live, agentState);
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: right-click is a pointer-only shortcut; the "⋯" button inside is the keyboard/AT path to the same menu.
    <div
      data-testid="project-row"
      onContextMenu={(event) => {
        event.preventDefault();
        onOpenMenu(event.clientX, event.clientY);
      }}
      className={cn(
        "group flex items-center gap-1 rounded-lg border pr-[7px]",
        active ? "border-edge bg-selected" : "border-transparent hover:bg-selected",
      )}
    >
      <button
        type="button"
        onClick={onSelect}
        className="flex min-w-0 flex-1 items-start gap-2 py-2 pl-[11px] text-left"
      >
        <ProjectIcon
          filled={Boolean(color)}
          className={cn(
            "mt-px flex-none",
            !color && (active ? "text-dim" : "text-faint"),
          )}
          style={color ? { color } : undefined}
        />
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span
            className={cn("w-full truncate text-xs", !color && "text-foreground")}
            style={color ? { color } : undefined}
          >
            {project.name}
          </span>
          {unlinked && (
            <span
              className="w-full truncate text-[10px] text-faint"
              data-testid="project-enrollment-hint"
            >
              {project.enrollment_hint
                ? `was: ${project.enrollment_hint}`
                : "no machine"}
            </span>
          )}
        </span>
      </button>
      <button
        type="button"
        title="Project menu"
        onClick={(event) => {
          const rect = event.currentTarget.getBoundingClientRect();
          onOpenMenu(rect.left, rect.bottom + 4);
        }}
        className="h-5 w-5 flex-none rounded-md text-[13px] leading-none text-dim opacity-0 hover:bg-hover hover:text-bright focus-visible:opacity-100 group-hover:opacity-100 pointer-coarse:h-8 pointer-coarse:w-8 pointer-coarse:opacity-100"
      >
        ⋯
      </button>
      <span
        className={cn("flex-none text-[9px] leading-none", presence.tone)}
        title={presence.title}
        data-testid="sidebar-presence"
        data-agent-state={presence.agentState}
      >
        {presence.glyph}
      </span>
    </div>
  );
}

function presenceLook(
  live: boolean,
  agentState: AgentState | undefined,
): { glyph: string; tone: string; title: string; agentState?: AgentState } {
  if (!live) return { glyph: "○", tone: "text-absent", title: "No shell running" };
  const look = agentStateLook(agentState);
  if (!look) return { glyph: "●", tone: "text-ok", title: "A shell is running" };
  return { ...look, agentState };
}

function RucksackRow({ active, onOpen }: { active: boolean; onOpen: () => void }) {
  return (
    <button
      type="button"
      title="Rucksack — the bag carried onto your Machines"
      data-testid="open-rucksack"
      onClick={onOpen}
      className={cn(
        "group flex items-center gap-2 rounded-lg border px-[11px] py-2 text-left",
        active ? "border-edge bg-selected" : "border-transparent hover:bg-selected",
      )}
    >
      <RucksackIcon className="flex-none text-faint" />
      <span className="min-w-0 flex-1 truncate text-xs text-mid group-hover:text-foreground">
        Rucksack
      </span>
    </button>
  );
}

function GlobalNotebookRow({
  active,
  onOpen,
}: {
  active: boolean;
  onOpen: () => void;
}) {
  return (
    <button
      type="button"
      title="Notebook — your personal notebook, carried into every Project"
      data-testid="open-global-notebook"
      onClick={onOpen}
      className={cn(
        "group flex items-center gap-2 rounded-lg border px-[11px] py-2 text-left",
        active ? "border-edge bg-selected" : "border-transparent hover:bg-selected",
      )}
    >
      <NotebookIcon className="flex-none text-faint" />
      <span className="min-w-0 flex-1 truncate text-xs text-mid group-hover:text-foreground">
        Notebook
      </span>
    </button>
  );
}

function MachineRow({
  machine,
  active,
  connected,
  osUpdates,
  onOpen,
  onOpenMenu,
}: {
  machine: Machine;
  active: boolean;
  connected: boolean;
  osUpdates: OsUpdates | undefined;
  onOpen: () => void;
  onOpenMenu: (x: number, y: number) => void;
}) {
  const color = machine.color || undefined;
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: right-click is a pointer-only shortcut; the "⋯" button inside is the keyboard/AT path to the same menu.
    <div
      data-testid="machine-row"
      onContextMenu={(event) => {
        event.preventDefault();
        onOpenMenu(event.clientX, event.clientY);
      }}
      className={cn(
        "group flex items-center gap-1 rounded-lg border pr-[7px]",
        active ? "border-edge bg-selected" : "border-transparent hover:bg-selected",
      )}
    >
      <button
        type="button"
        title="Machine setup"
        onClick={onOpen}
        className="flex min-w-0 flex-1 items-center gap-2 py-1.5 pl-[11px] text-left"
      >
        <MachineIcon
          filled={Boolean(color)}
          className={cn("flex-none", !color && "text-faint")}
          style={color ? { color } : undefined}
        />
        <span
          className={cn("min-w-0 truncate text-xs", !color && "text-mid")}
          style={color ? { color } : undefined}
        >
          {machine.name}
        </span>
      </button>
      <button
        type="button"
        title="Machine menu"
        onClick={(event) => {
          const rect = event.currentTarget.getBoundingClientRect();
          onOpenMenu(rect.left, rect.bottom + 4);
        }}
        className="h-5 w-5 flex-none rounded-md text-[13px] leading-none text-dim opacity-0 hover:bg-hover hover:text-bright focus-visible:opacity-100 group-hover:opacity-100 pointer-coarse:h-8 pointer-coarse:w-8 pointer-coarse:opacity-100"
      >
        ⋯
      </button>
      <OsUpdatesMarker osUpdates={osUpdates} />
      <span
        className={cn(
          "flex-none text-[9px] leading-none",
          connected ? "text-ok" : "text-absent",
        )}
        title={connected ? "Outpost connected" : "Outpost disconnected"}
        data-testid="machine-connected-dot"
      >
        {connected ? "●" : "○"}
      </span>
    </div>
  );
}

const PRESET_COLOR_BY_NAME = {
  red: "#e5675e",
  orange: "#e0894a",
  amber: "#e3b341",
  green: "#5fb672",
  teal: "#48b3a3",
  blue: "#5c93da",
  violet: "#9a7fe0",
  pink: "#d983b5",
} as const;
const PRESET_COLORS = Object.values(PRESET_COLOR_BY_NAME);

function ColorPicker({
  current,
  onPick,
  onPickCustom,
}: {
  current: string;
  onPick: (color: string) => void;
  onPickCustom: (color: string) => void;
}) {
  const active = current.toLowerCase();
  const isPreset = PRESET_COLORS.some((c) => c === active);
  return (
    <div className="mt-1 border-edge border-t px-2 pt-2 pb-1">
      <div className="mb-1.5 px-0.5 text-[10px] text-faint uppercase tracking-[.08em]">
        Colour
      </div>
      <div className="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          title="Default colour"
          onClick={() => onPick("")}
          className={cn(
            "flex h-5 w-5 items-center justify-center rounded-full border border-edge text-[11px] text-faint leading-none hover:text-bright",
            active === "" &&
              "ring-2 ring-primary-edge ring-offset-1 ring-offset-surface",
          )}
        >
          ⦸
        </button>
        {PRESET_COLORS.map((color) => (
          <button
            key={color}
            type="button"
            title={color}
            onClick={() => onPick(color)}
            style={{ backgroundColor: color }}
            className={cn(
              "h-5 w-5 rounded-full",
              active === color &&
                "ring-2 ring-primary-edge ring-offset-1 ring-offset-surface",
            )}
          />
        ))}
        <label
          title="Custom colour"
          className={cn(
            "relative h-5 w-5 cursor-pointer overflow-hidden rounded-full border border-edge",
            !isPreset &&
              active !== "" &&
              "ring-2 ring-primary-edge ring-offset-1 ring-offset-surface",
          )}
          style={{
            background:
              !isPreset && active !== ""
                ? active
                : "conic-gradient(#e5675e,#e3b341,#5fb672,#48b3a3,#5c93da,#9a7fe0,#d983b5,#e5675e)",
          }}
        >
          <input
            type="color"
            value={!isPreset && active !== "" ? active : "#5c93da"}
            onChange={(event) => onPickCustom(event.target.value)}
            className="absolute inset-0 cursor-pointer opacity-0"
          />
        </label>
      </div>
    </div>
  );
}

function EmptyList({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <div className="flex flex-col px-3 py-4">
      <Button
        variant="primary"
        onClick={onClick}
        className="self-start"
        data-testid="empty-state-action"
      >
        {label}
      </Button>
    </div>
  );
}
