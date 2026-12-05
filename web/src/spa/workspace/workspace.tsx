import { useCallback, useRef, useState } from "react";
import type { LayoutNode, Machine, OpenProjectResult, Project } from "@/api/types";
import { useMaxWidth } from "@/hooks/use-max-width";
import { useNextFrame } from "@/hooks/use-next-frame";
import { useShellHeight } from "@/hooks/use-shell-height";
import { useWindowKeydown } from "@/hooks/use-window-keydown";
import { cn } from "@/lib/utils";
import {
  useDisableEditorTunnel,
  useEnableEditorTunnel,
  useRestartEditorTunnel,
} from "@/queries/use-editor-tunnel";
import { useEditMachine, useMachines } from "@/queries/use-machines";
import { useMe } from "@/queries/use-me";
import { useNotebookLivePush } from "@/queries/use-notebook";
import { useDismissParcel } from "@/queries/use-parcels";
import {
  useCreateTerminal,
  useDeleteTerminal,
  useEditProject,
  useOpenedProject,
  useProjects,
  useSaveLayout,
} from "@/queries/use-projects";
import { useRefreshRepoStatus } from "@/queries/use-repo-status";
import { useStatus } from "@/queries/use-status";
import { reportedAgentState } from "@/workspace/agent-state";
import { MOBILE_MAX_WIDTH_PX } from "@/workspace/breakpoints";
import { type Drawer, toggleDrawer } from "@/workspace/drawer";
import { editorOpenForProject } from "@/workspace/editor-tunnel";
import { EditorTunnelModal } from "@/workspace/editor-tunnel-modal";
import { sendFilesToTerminal } from "@/workspace/file-drop";
import { GlobalNotebookView } from "@/workspace/global-notebook-view";
import { Inspector } from "@/workspace/inspector";
import { useSectionCollapse } from "@/workspace/inspector-sections";
import {
  closePane,
  minimizeOthers,
  paneIds,
  resizeSplit,
  type SplitDir,
  splitPane,
  toggleMinified,
  visiblePaneIds,
} from "@/workspace/layout";
import { LinkMachineModal } from "@/workspace/link-machine-modal";
import { liveMachine } from "@/workspace/machine-status";
import { MachineView } from "@/workspace/machine-view";
import { MiniStrip } from "@/workspace/mini-strip";
import { MobileKeyBar } from "@/workspace/mobile-key-bar";
import { NewProjectModal } from "@/workspace/new-project-modal";
import { useNotebookOpen } from "@/workspace/notebook-open";
import { NotebookPanel } from "@/workspace/notebook-panel";
import { PlainHttpNotice } from "@/workspace/plain-http-notice";
import { RemoveMachineModal } from "@/workspace/remove-machine-modal";
import { RemoveProjectModal } from "@/workspace/remove-project-modal";
import { reportedTelemetry } from "@/workspace/reported-telemetry";
import { RucksackView } from "@/workspace/rucksack-view";
import { SessionView } from "@/workspace/session-view";
import { Sidebar } from "@/workspace/sidebar";
import { SpawnInfoModal } from "@/workspace/spawn-info-modal";
import { StatusBar } from "@/workspace/status-bar";
import { terminalOffer as terminalOfferOn } from "@/workspace/terminal-offer";
import { getTerminalHandle } from "@/workspace/terminal-registry";
import { Toast, useToast } from "@/workspace/toast";
import { UpgradeMachineModal } from "@/workspace/upgrade-machine-modal";
import { useSidebarView } from "@/workspace/use-sidebar-view";
import { useWorkspaceShortcuts } from "@/workspace/use-workspace-shortcuts";
import {
  loadWorkspacePlace,
  type Selection,
  saveWorkspacePlace,
  type WorkspacePlace,
} from "@/workspace/workspace-place";

type ModalState =
  | { kind: "new-project"; machineId?: number }
  | { kind: "spawn-info" }
  | { kind: "link-machine"; project: Project }
  | { kind: "remove-project"; project: Project }
  | { kind: "remove-machine"; machine: Machine }
  | { kind: "upgrade-machine"; machine: Machine }
  | { kind: "editor-tunnel"; project: Project }
  | null;

function placeOnRememberedProject(place: WorkspacePlace): WorkspacePlace {
  return {
    ...place,
    selection: { kind: "project", id: place.rememberedProjectId },
  };
}

function focusWithinLayout(
  layout: LayoutNode | null,
  requestedId: number | null,
): number | null {
  if (!layout) return requestedId;
  const ids = visiblePaneIds(layout);
  if (!ids.length) return null;
  return requestedId != null && ids.includes(requestedId) ? requestedId : ids[0];
}

function keepsEscapeForItself(target: EventTarget | null): boolean {
  const element = target as HTMLElement | null;
  if (!element || element.dataset.escapeExit != null) return false;
  return (
    element.tagName === "INPUT" ||
    element.tagName === "TEXTAREA" ||
    element.tagName === "SELECT" ||
    element.isContentEditable
  );
}

export function Workspace() {
  const { data: me } = useMe();
  const { data: projects, isLoading, isError } = useProjects();
  const { data: machines } = useMachines();

  const [place, setPlace] = useState<WorkspacePlace>(loadWorkspacePlace);
  const placeRef = useRef(place);
  placeRef.current = place;
  const movePlace = useCallback(
    (change: (current: WorkspacePlace) => WorkspacePlace) => {
      const next = change(placeRef.current);
      placeRef.current = next;
      setPlace(next);
      saveWorkspacePlace(next);
    },
    [],
  );
  const { selection, rememberedProjectId } = place;
  const isProjectView = selection.kind === "project";

  const selected: Project | null =
    projects?.find((p) => p.id === rememberedProjectId) ?? projects?.[0] ?? null;

  const isMobile = useMaxWidth(MOBILE_MAX_WIDTH_PX);
  const [openDrawer, setOpenDrawer] = useState<Drawer | null>(null);

  const notebook = useNotebookOpen();
  const sidebarView = useSidebarView();

  useNotebookLivePush();

  const gitCollapse = useSectionCollapse("git", false);
  const githubCollapse = useSectionCollapse("github", false);
  const repoWatchProjectId =
    selected != null && selected.machine_id != null && isProjectView
      ? selected.id
      : null;

  const { data: status } = useStatus(repoWatchProjectId);
  const projectHasLivePty = useCallback(
    (projectId: number) => status?.projects.includes(projectId) ?? false,
    [status],
  );
  const projectAgentState = useCallback(
    (projectId: number) => reportedAgentState(status?.project_agent_states, projectId),
    [status],
  );
  const terminalAgentState = useCallback(
    (terminalId: number) =>
      reportedAgentState(status?.terminal_agent_states, terminalId),
    [status],
  );
  const machineConnected = useCallback(
    (machineId: number) =>
      liveMachine(
        machines?.find((machine) => machine.id === machineId) ?? null,
        status?.machines[String(machineId)],
      )?.connected ?? false,
    [machines, status],
  );

  const machineOsUpdates = useCallback(
    (machineId: number) => status?.os_updates[String(machineId)],
    [status],
  );

  const selectedMachine =
    selected?.machine_id != null
      ? (machines?.find((machine) => machine.id === selected.machine_id) ?? null)
      : null;
  const selectedMachineLive =
    selected?.machine_id != null
      ? liveMachine(selectedMachine, status?.machines[String(selected.machine_id)])
      : null;

  const terminalOffer = terminalOfferOn(
    selected?.machine_name ?? "The Machine",
    selectedMachine,
    selected?.machine_id != null ? status?.machines[String(selected.machine_id)] : null,
  );
  const terminalNotice = terminalOffer.kind === "open" ? null : terminalOffer.notice;

  const linkedProjectId = selected?.machine_id != null ? selected.id : null;
  const { data: opened, isError: openFailed } = useOpenedProject(
    linkedProjectId,
    selected?.machine_id ?? null,
  );
  const [session, setSession] = useState<OpenProjectResult | null>(null);
  const [adoptedOpened, setAdoptedOpened] = useState<OpenProjectResult | null>(null);
  if (opened != null && adoptedOpened !== opened) {
    setAdoptedOpened(opened);
    setSession(opened);
  }

  const current =
    session && selected && session.project_id === selected.id ? session : null;
  const terminals = current?.terminals ?? [];
  const sessionId = current?.session_id ?? null;
  const openLayout = current?.layout ?? null;

  const [layout, setLayout] = useState<LayoutNode | null>(null);
  const [adoptedOpenLayout, setAdoptedOpenLayout] = useState<LayoutNode | null>(null);
  if (adoptedOpenLayout !== openLayout) {
    setAdoptedOpenLayout(openLayout);
    setLayout(openLayout);
  }
  const layoutRef = useRef<LayoutNode | null>(null);
  layoutRef.current = layout;

  const { toast, showToast } = useToast();

  const { mutate: createTerminal } = useCreateTerminal(sessionId);
  const { mutate: deleteTerminal } = useDeleteTerminal();
  const { mutate: saveLayout } = useSaveLayout(sessionId);

  const [requestedFocusId, setRequestedFocusId] = useState<number | null>(null);
  const focusedTerminalId = focusWithinLayout(layout, requestedFocusId);
  if (focusedTerminalId !== requestedFocusId) setRequestedFocusId(focusedTerminalId);
  const onNextFrame = useNextFrame();

  const splitTerminal = useCallback(
    (targetTerminalId: number, dir: SplitDir) => {
      const tree = layoutRef.current;
      if (sessionId == null || tree == null) return;
      if (terminalNotice != null) {
        showToast(terminalNotice);
        return;
      }
      createTerminal(undefined, {
        onSuccess: (created) => {
          const next = splitPane(tree, targetTerminalId, dir, created.id);
          setLayout(next);
          setRequestedFocusId(created.id);
          saveLayout(next, { onSuccess: setSession });
        },
        onError: (error) => showToast(error.message),
      });
    },
    [sessionId, terminalNotice, createTerminal, saveLayout, showToast],
  );

  const openFirstTerminal = useCallback(() => {
    if (sessionId == null || terminalNotice != null) return;
    createTerminal(undefined, {
      onSuccess: (created) => {
        const next: LayoutNode = {
          type: "pane",
          terminal_id: created.id,
          minified: false,
        };
        setLayout(next);
        setRequestedFocusId(created.id);
        saveLayout(next, { onSuccess: setSession });
      },
      onError: (error) => showToast(error.message),
    });
  }, [sessionId, terminalNotice, createTerminal, saveLayout, showToast]);

  const closeTerminal = useCallback(
    (targetTerminalId: number) => {
      const tree = layoutRef.current;
      if (tree == null) return;
      deleteTerminal(targetTerminalId, {
        onSuccess: () => {
          const healed = closePane(layoutRef.current ?? tree, targetTerminalId);
          setLayout(healed);
          const survivors = healed ? paneIds(healed) : [];
          setRequestedFocusId(survivors[0] ?? null);
          if (healed) {
            saveLayout(healed, { onSuccess: setSession });
          } else {
            setSession((prev) =>
              prev ? { ...prev, terminals: [], layout: null } : prev,
            );
          }
        },
      });
    },
    [deleteTerminal, saveLayout],
  );

  const minifyTerminal = useCallback(
    (targetTerminalId: number) => {
      const tree = layoutRef.current;
      if (tree == null) return;
      const next = toggleMinified(tree, targetTerminalId);
      setLayout(next);
      saveLayout(next, { onSuccess: setSession });
    },
    [saveLayout],
  );

  const minimizeOtherTerminals = useCallback(
    (targetTerminalId: number) => {
      const tree = layoutRef.current;
      if (tree == null) return;
      const next = minimizeOthers(tree, targetTerminalId);
      if (next !== tree) {
        setLayout(next);
        saveLayout(next, { onSuccess: setSession });
      }
      setRequestedFocusId(targetTerminalId);
      onNextFrame(() => getTerminalHandle(targetTerminalId)?.focus());
    },
    [saveLayout, onNextFrame],
  );

  const resizeLayout = useCallback((path: number[], sizes: number[]) => {
    setLayout((prev) => (prev ? resizeSplit(prev, path, sizes) : prev));
  }, []);
  const commitLayout = useCallback(() => {
    if (layoutRef.current) saveLayout(layoutRef.current);
  }, [saveLayout]);

  const { mutate: editMachine } = useEditMachine();
  const { mutate: editProject } = useEditProject();

  const { mutate: refreshRepoStatus } = useRefreshRepoStatus();
  const { mutate: enableEditorTunnel } = useEnableEditorTunnel();
  const { mutate: restartEditorTunnel } = useRestartEditorTunnel();
  const { mutate: disableEditorTunnel } = useDisableEditorTunnel();

  const { mutate: dismissParcel } = useDismissParcel();

  const [modal, setModal] = useState<ModalState>(null);

  const toggleSidebarDrawer = useCallback(
    () => setOpenDrawer((current) => toggleDrawer(current, "sidebar")),
    [],
  );
  const toggleInspectorDrawer = useCallback(() => {
    if (!isProjectView) return;
    setOpenDrawer((current) => toggleDrawer(current, "inspector"));
  }, [isProjectView]);
  const toggleNotebookDrawer = useCallback(() => {
    if (!isProjectView) return;
    setOpenDrawer((current) => toggleDrawer(current, "notebook"));
  }, [isProjectView]);
  const closeDrawers = useCallback(() => setOpenDrawer(null), []);

  const select = useCallback(
    (next: Selection) => {
      movePlace((current) => ({ ...current, selection: next }));
      setOpenDrawer(null);
    },
    [movePlace],
  );
  const selectProject = useCallback(
    (projectId: number) => {
      movePlace(() => ({
        selection: { kind: "project", id: projectId },
        rememberedProjectId: projectId,
      }));
      setOpenDrawer(null);
    },
    [movePlace],
  );
  const selectMachine = useCallback(
    (machineId: number | "new") => select({ kind: "machine", id: machineId }),
    [select],
  );
  const selectRucksack = useCallback(() => select({ kind: "rucksack" }), [select]);
  const selectGlobalNotebook = useCallback(
    () => select({ kind: "global-notebook" }),
    [select],
  );
  const returnToProject = useCallback(() => {
    movePlace(placeOnRememberedProject);
    setOpenDrawer(null);
  }, [movePlace]);

  useWindowKeydown(
    (event) => {
      if (event.key !== "Escape") return;
      if (event.defaultPrevented || modal != null) return;
      if (keepsEscapeForItself(event.target)) return;
      returnToProject();
    },
    { enabled: !isProjectView },
  );

  const {
    height: viewportHeight,
    offsetTop: viewportOffsetTop,
    keyboardOpen,
  } = useShellHeight(isMobile);

  const focusTerminal = useCallback((terminalId: number) => {
    setRequestedFocusId(terminalId);
    getTerminalHandle(terminalId)?.focus();
  }, []);

  const focusedReport = reportedTelemetry(
    focusedTerminalId != null ? status?.terminals[String(focusedTerminalId)] : null,
  );

  const dropFilesToTerminal = useCallback(
    (terminalId: number, files: File[]) => {
      void sendFilesToTerminal(files, {
        terminalId,
        machineName: selected?.machine_name ?? "the machine",
        showToast,
        focus: focusTerminal,
      });
    },
    [selected?.machine_name, showToast, focusTerminal],
  );

  const insertPromptIntoTerminal = useCallback(
    (body: string) => {
      if (focusedTerminalId == null) {
        showToast("Focus a Terminal first to insert a prompt");
        return;
      }
      const handle = getTerminalHandle(focusedTerminalId);
      if (!handle) return;
      closeDrawers();
      handle.sendText(body);
      handle.focus();
      showToast("Prompt inserted into the Terminal");
    },
    [focusedTerminalId, showToast, closeDrawers],
  );

  const openEditorUri = useCallback((uri: string) => {
    setModal(null);
    window.location.href = uri;
  }, []);

  useWorkspaceShortcuts({
    split: (direction) => {
      if (isProjectView && focusedTerminalId != null) {
        splitTerminal(focusedTerminalId, direction === "vertical" ? "row" : "col");
      }
    },
    openEditor: () => {
      if (!isProjectView || selected == null) return;
      if (modal != null && modal.kind !== "editor-tunnel") return;
      const decision = editorOpenForProject({ status, project: selected });
      if (decision.kind === "open") {
        openEditorUri(decision.uri);
        return;
      }
      setModal({ kind: "editor-tunnel", project: selected });
    },
  });

  if (isError) {
    return (
      <div
        className="flex h-dvh items-center justify-center bg-background text-xs text-dim"
        style={{ paddingTop: "var(--shell-top)" }}
      >
        Could not load Projects.
      </div>
    );
  }

  return (
    <div
      className="flex h-dvh flex-col overflow-hidden bg-background text-foreground"
      style={{
        paddingTop: "var(--shell-top)",
        ...(viewportHeight != null ? { height: viewportHeight } : {}),
        ...(viewportOffsetTop !== 0
          ? { transform: `translateY(${viewportOffsetTop}px)` }
          : {}),
      }}
    >
      <PlainHttpNotice />
      <div className="flex min-h-0 flex-1">
        <Sidebar
          view={sidebarView.view}
          onViewChange={sidebarView.setView}
          isMobile={isMobile}
          projects={projects ?? []}
          machines={machines ?? []}
          isLoading={isLoading}
          selectedProjectId={
            selection.kind === "project" ? (selected?.id ?? null) : null
          }
          selectedMachineId={selection.kind === "machine" ? selection.id : null}
          rucksackActive={selection.kind === "rucksack"}
          globalNotebookActive={selection.kind === "global-notebook"}
          projectHasLivePty={projectHasLivePty}
          projectAgentState={projectAgentState}
          machineConnected={machineConnected}
          machineOsUpdates={machineOsUpdates}
          drawerOpen={openDrawer === "sidebar"}
          onSelectProject={selectProject}
          onNewProject={(machineId) => setModal({ kind: "new-project", machineId })}
          onRequestRemove={(project) => setModal({ kind: "remove-project", project })}
          onRequestLink={(project) => setModal({ kind: "link-machine", project })}
          onAddMachine={() => selectMachine("new")}
          onOpenRucksack={selectRucksack}
          onOpenGlobalNotebook={selectGlobalNotebook}
          onOpenMachine={(machine) => selectMachine(machine.id)}
          onRequestRemoveMachine={(machine) =>
            setModal({ kind: "remove-machine", machine })
          }
          onSetProjectColor={(project, color) =>
            editProject(
              { projectId: project.id, color },
              { onError: () => showToast("Could not set the colour.") },
            )
          }
          onTogglePin={(project) =>
            editProject(
              { projectId: project.id, pinned: !project.pinned },
              {
                onError: () =>
                  showToast(
                    project.pinned
                      ? "Could not unpin the project."
                      : "Could not pin the project.",
                  ),
              },
            )
          }
          onSetMachineColor={(machine, color) =>
            editMachine(
              { machineId: machine.id, color },
              { onError: () => showToast("Could not set the colour.") },
            )
          }
        />
        <main
          className={cn(
            "flex min-h-0 min-w-0 flex-1 flex-col border-l border-border",
            !isProjectView && "hidden",
          )}
        >
          <SessionView
            project={selected}
            layout={layout}
            openFailed={openFailed}
            sessionLoaded={current != null}
            machinesLoaded={machines != null}
            hasMachine={(machines ?? []).length > 0}
            focusedTerminalId={focusedTerminalId}
            terminalAgentState={terminalAgentState}
            onFocusTerminal={focusTerminal}
            onSplit={splitTerminal}
            onToggleMinified={minifyTerminal}
            onMinimizeOthers={minimizeOtherTerminals}
            onClose={closeTerminal}
            onDropFiles={dropFilesToTerminal}
            terminalOffer={terminalOffer}
            onOpenTerminal={openFirstTerminal}
            onResize={resizeLayout}
            onCommitLayout={commitLayout}
            onAddMachine={() => selectMachine("new")}
            onNewProject={() => setModal({ kind: "new-project" })}
            onLinkMachine={(project) => setModal({ kind: "link-machine", project })}
          />
          <MiniStrip
            projectSelected={isProjectView && selected != null}
            repoStatus={
              selected != null ? (status?.repos[String(selected.id)] ?? null) : null
            }
            telemetry={focusedReport?.telemetry ?? null}
          />
        </main>
        {isProjectView && selected && (isMobile || notebook.open) && (
          <NotebookPanel
            key={selected.id}
            project={selected}
            drawerOpen={isMobile && openDrawer === "notebook"}
            showToast={showToast}
            onInsertPrompt={insertPromptIntoTerminal}
            onClose={isMobile ? closeDrawers : notebook.close}
          />
        )}
        {selection.kind === "machine" && (
          <main className="flex min-h-0 min-w-0 flex-1 flex-col border-l border-border">
            <MachineView
              machineId={selection.id}
              onNavigateProject={selectProject}
              onRemoveMachine={(machine) =>
                setModal({ kind: "remove-machine", machine })
              }
              onUpgradeMachine={(machine) =>
                setModal({ kind: "upgrade-machine", machine })
              }
            />
          </main>
        )}
        {selection.kind === "rucksack" && (
          <main className="flex min-h-0 min-w-0 flex-1 flex-col border-l border-border">
            <RucksackView />
          </main>
        )}
        {selection.kind === "global-notebook" && (
          <main className="flex min-h-0 min-w-0 flex-1 flex-col border-l border-border">
            <GlobalNotebookView />
          </main>
        )}
        {isProjectView && selected && (
          <Inspector
            project={selected}
            drawerOpen={openDrawer === "inspector"}
            machine={selectedMachine}
            machineLive={selectedMachineLive}
            repoStatus={status?.repos[String(selected.id)] ?? null}
            repoWatching={repoWatchProjectId != null}
            gitCollapsed={gitCollapse.collapsed}
            onToggleGit={gitCollapse.toggle}
            githubCollapsed={githubCollapse.collapsed}
            onToggleGithub={githubCollapse.toggle}
            onRefreshRepo={() =>
              refreshRepoStatus(selected.id, {
                onError: (error) => showToast(error.message),
              })
            }
            parcels={status?.parcels}
            onDismissParcel={(parcelId) =>
              dismissParcel(parcelId, {
                onError: (error) => showToast(error.message),
              })
            }
            hasTerminals={terminals.length > 0}
            telemetry={focusedReport?.telemetry ?? null}
            telemetryAgent={focusedReport?.agent ?? null}
            onShowSpawnInfo={() => setModal({ kind: "spawn-info" })}
            onUpgradeMachine={() => {
              if (selectedMachine) {
                setModal({ kind: "upgrade-machine", machine: selectedMachine });
              }
            }}
            tunnel={
              selected.machine_id != null
                ? status?.tunnels[String(selected.machine_id)]
                : undefined
            }
            osUpdates={
              selected.machine_id != null
                ? status?.os_updates[String(selected.machine_id)]
                : undefined
            }
            upgradeFailure={
              selected.machine_id != null
                ? status?.outpost_upgrade_failures[String(selected.machine_id)]
                : undefined
            }
            onEnableTunnel={() => {
              if (selected.machine_id != null) {
                enableEditorTunnel(selected.machine_id, {
                  onError: (error) => showToast(error.message),
                });
              }
            }}
            onRestartTunnel={() => {
              if (selected.machine_id != null) {
                restartEditorTunnel(selected.machine_id, {
                  onError: (error) => showToast(error.message),
                });
              }
            }}
            onDisableTunnel={() => {
              if (selected.machine_id != null) {
                disableEditorTunnel(selected.machine_id, {
                  onError: (error) => showToast(error.message),
                });
              }
            }}
            onLinkMachine={() => setModal({ kind: "link-machine", project: selected })}
          />
        )}
        {isMobile && openDrawer && (
          // biome-ignore lint/a11y/noStaticElementInteractions: a dismiss scrim; the drawer's own toggle in the status bar is the button/keyboard path to the same close.
          <div
            data-testid="drawer-scrim"
            onClick={closeDrawers}
            className="fixed inset-0 z-40 bg-black/50"
            role="presentation"
          />
        )}
      </div>
      {isMobile && isProjectView && focusedTerminalId != null && (
        <MobileKeyBar
          focusedTerminalId={focusedTerminalId}
          showToast={showToast}
          onPasteFiles={dropFilesToTerminal}
        />
      )}
      <StatusBar
        username={me?.username}
        version={status?.version}
        isMobile={isMobile}
        keyboardOpen={keyboardOpen}
        sidebarView={sidebarView.view}
        onSidebarViewChange={sidebarView.setView}
        inspectorAvailable={isProjectView}
        onToggleSidebar={toggleSidebarDrawer}
        onToggleInspector={toggleInspectorDrawer}
        notebookOpen={isMobile ? openDrawer === "notebook" : notebook.open}
        onToggleNotebook={
          isProjectView
            ? isMobile
              ? toggleNotebookDrawer
              : notebook.toggle
            : undefined
        }
      />

      {modal?.kind === "new-project" && (
        <NewProjectModal
          machines={machines ?? []}
          defaultMachineId={modal.machineId ?? selected?.machine_id ?? null}
          onClose={() => setModal(null)}
          onCreated={(project) => {
            setModal(null);
            selectProject(project.id);
            showToast(`Project added on ${project.machine_name ?? "its machine"}`);
          }}
          onAddMachine={() => {
            setModal(null);
            selectMachine("new");
          }}
        />
      )}
      {modal?.kind === "link-machine" && (
        <LinkMachineModal
          project={modal.project}
          machines={machines ?? []}
          machineConnected={machineConnected}
          onClose={() => setModal(null)}
          onLinked={(project) => {
            setModal(null);
            selectProject(project.id);
            showToast(
              `${project.name} linked to ${project.machine_name ?? "the machine"}`,
            );
          }}
          onAddMachine={() => {
            setModal(null);
            selectMachine("new");
          }}
        />
      )}
      {modal?.kind === "remove-project" && (
        <RemoveProjectModal
          project={modal.project}
          onClose={() => setModal(null)}
          onRemoved={(project) => {
            setModal(null);
            movePlace((current) =>
              current.rememberedProjectId === project.id
                ? {
                    selection:
                      current.selection.kind === "project"
                        ? { kind: "project", id: null }
                        : current.selection,
                    rememberedProjectId: null,
                  }
                : current,
            );
            showToast(`Removed ${project.name}`);
          }}
        />
      )}
      {modal?.kind === "remove-machine" && (
        <RemoveMachineModal
          machine={modal.machine}
          connected={
            liveMachine(modal.machine, status?.machines[String(modal.machine.id)])
              ?.connected ?? false
          }
          onClose={() => setModal(null)}
          onRemoved={(machine) => {
            movePlace((current) =>
              current.selection.kind === "machine" &&
              current.selection.id === machine.id
                ? placeOnRememberedProject(current)
                : current,
            );
            showToast(`Removed ${machine.name}`);
          }}
        />
      )}
      {modal?.kind === "upgrade-machine" && (
        <UpgradeMachineModal
          machine={modal.machine}
          onClose={() => setModal(null)}
          onUpgradeSent={(machine) => {
            setModal(null);
            showToast(`Upgrade sent to ${machine.name} — it restarts and reconnects`);
          }}
        />
      )}
      {modal?.kind === "spawn-info" && selected && (
        <SpawnInfoModal project={selected} onClose={() => setModal(null)} />
      )}
      {modal?.kind === "editor-tunnel" && (
        <EditorTunnelModal
          project={modal.project}
          status={status}
          onOpen={openEditorUri}
          onClose={() => setModal(null)}
        />
      )}
      <Toast message={toast} />
    </div>
  );
}
