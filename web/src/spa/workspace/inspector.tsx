import { type ReactNode, useState } from "react";
import type {
  EditorTunnel,
  Machine,
  OsUpdates,
  ParcelStatus,
  Project,
  RepoGit,
  RepoGithub,
  RepoPr,
  RepoStatus,
  Telemetry,
} from "@/api/types";
import { IconButton } from "@/components/ui/icon-button";
import { usePanelWidth } from "@/hooks/use-panel-width";
import { relativeTime } from "@/lib/relative-time";
import { cn } from "@/lib/utils";
import {
  branchLabel,
  checksIndicator,
  diffStat,
  type GithubView,
  githubBlock,
  githubLinks,
  githubView,
  headerBranch,
  vsDefaultLine,
} from "@/workspace/github-section";
import {
  AgentIcon,
  GitBranchIcon,
  GithubIcon,
  MachineIcon,
  ParcelIcon,
  ProjectIcon,
  TunnelIcon,
} from "@/workspace/icons";
import {
  NO_LIMITS_NOTE,
  NO_TELEMETRY_NOTE,
  useSectionCollapse,
} from "@/workspace/inspector-sections";
import { InstallGuideModal, type InstallTool } from "@/workspace/install-guide-modal";
import {
  ConfigDirRows,
  ConnectionRow,
  EditorTunnelRows,
  NoHarnessNote,
  OsUpdatesMarker,
  OsUpdatesRow,
  OutpostRow,
  ToolRow,
  TunnelStateLabel,
} from "@/workspace/machine-rows";
import {
  AGENT_TOOL_FIELDS,
  type MachineLive,
  machineAccentColor,
  machineFitness,
} from "@/workspace/machine-status";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { WindowBar } from "@/workspace/meter";
import { ModelBadge } from "@/workspace/model-badge";
import { modelFamilyColor } from "@/workspace/model-family";
import { PanelResizeHandle } from "@/workspace/panel-resize";
import {
  type ParcelPdfRequest,
  type ParcelRow,
  parcelRows,
  parcelsWaitingLabel,
} from "@/workspace/parcels";
import {
  type ReportingAgent,
  telemetrySectionTitle,
} from "@/workspace/reported-telemetry";
import { Row } from "@/workspace/rows";

interface InspectorProps {
  project: Project;
  machine: Machine | null;
  machineLive: MachineLive | null;
  repoStatus: RepoStatus | null;
  repoWatching: boolean;
  gitCollapsed: boolean;
  onToggleGit: () => void;
  githubCollapsed: boolean;
  onToggleGithub: () => void;
  onRefreshRepo: () => void;
  parcels: Record<string, ParcelStatus> | undefined;
  onDismissParcel: (parcelId: string) => void;
  onRenderParcelPdf: (request: ParcelPdfRequest) => void;
  renderingParcelId: string | null;
  hasTerminals: boolean;
  telemetry: Telemetry | null;
  telemetryAgent: ReportingAgent | null;
  serverOutpostHash: string | null;
  onShowSpawnInfo: () => void;
  onUpgradeMachine: () => void;
  tunnel: EditorTunnel | undefined;
  osUpdates: OsUpdates | undefined;
  onEnableTunnel: () => void;
  onRestartTunnel: () => void;
  onDisableTunnel: () => void;
  onLinkMachine: () => void;
  drawerOpen?: boolean;
}

export function Inspector({
  project,
  machine,
  machineLive,
  repoStatus,
  repoWatching,
  gitCollapsed,
  onToggleGit,
  githubCollapsed,
  onToggleGithub,
  onRefreshRepo,
  parcels,
  onDismissParcel,
  onRenderParcelPdf,
  renderingParcelId,
  hasTerminals,
  telemetry,
  telemetryAgent,
  serverOutpostHash,
  onShowSpawnInfo,
  onUpgradeMachine,
  tunnel,
  osUpdates,
  onEnableTunnel,
  onRestartTunnel,
  onDisableTunnel,
  onLinkMachine,
  drawerOpen = false,
}: InspectorProps) {
  const { width, dragging, startDrag, reset } = usePanelWidth({
    storageKey: "inspector",
    defaultWidth: 360,
    minWidth: 280,
    maxWidth: 560,
    edge: "start",
  });

  const [installGuide, setInstallGuide] = useState<InstallTool | null>(null);

  const fitness = machineLive
    ? machineFitness(machineLive.tools, machineLive.connected)
    : null;

  const machineHealthAccent = machineAccentColor(machineLive, serverOutpostHash);

  const modelAccent = telemetry?.model ? modelFamilyColor(telemetry.model) : null;

  const machineConnected = machineLive?.connected ?? false;
  const repoView = githubView(
    repoStatus ?? undefined,
    project.machine_id != null,
    machineConnected,
    repoWatching,
  );
  const repoBranch = headerBranch(repoStatus ?? undefined);

  const parcelList = parcelRows(parcels, project.id);
  const parcelsWaiting = parcelsWaitingLabel(parcelList.length);

  return (
    <aside
      data-testid="inspector"
      data-drawer="inspector"
      data-open={drawerOpen}
      className="relative flex flex-none flex-col border-l border-border bg-panel"
      style={{ width }}
    >
      <div className="flex flex-1 flex-col overflow-y-auto">
        <CollapsibleSection
          name="project"
          title="project"
          testId="project-section"
          icon={<ProjectIcon className="flex-none" />}
          defaultCollapsed
          headerRight={
            <span
              data-testid="project-name"
              title={project.name}
              className="min-w-0 truncate text-[11px] text-mid"
            >
              {project.name}
            </span>
          }
        >
          <Row
            label="dir"
            buttons={
              <IconButton
                title="Show the spawn message a new Terminal sends"
                testId="project-info"
                onClick={onShowSpawnInfo}
              >
                ⓘ
              </IconButton>
            }
          >
            {project.remote_dir}
          </Row>
        </CollapsibleSection>

        <CollapsibleSection
          name="machine"
          title="machine"
          testId="machine-section"
          icon={<MachineIcon className="flex-none" />}
          accent={machineHealthAccent}
          defaultCollapsed
          headerRight={
            <>
              {project.machine_id != null && (
                <span
                  data-testid="machine-name"
                  title={machine?.name ?? project.machine_name ?? undefined}
                  className="min-w-0 truncate text-[11px] text-mid"
                >
                  {machine?.name ?? project.machine_name}
                </span>
              )}
              {fitness && (
                <span
                  data-testid="machine-fitness"
                  title={`${fitness.failed} of ${fitness.total} fit-for-work checks need attention`}
                  className="flex-none text-[10px] tabular-nums text-attention"
                >
                  {fitness.failed}/{fitness.total}
                </span>
              )}
              <OsUpdatesMarker osUpdates={osUpdates} />
            </>
          }
        >
          {project.machine_id == null ? (
            <Row
              label="name"
              buttons={
                <IconButton
                  title="Link a Machine to this Project"
                  testId="machine-link"
                  onClick={onLinkMachine}
                >
                  +
                </IconButton>
              }
            >
              <span className="text-dim">
                not linked
                {project.enrollment_hint ? ` · was: ${project.enrollment_hint}` : ""}
              </span>
            </Row>
          ) : (
            <>
              <ConnectionRow machine={machine} live={machineLive} />
              <OutpostRow
                live={machineLive}
                serverOutpostHash={serverOutpostHash}
                onUpgrade={onUpgradeMachine}
              />
              <OsUpdatesRow osUpdates={osUpdates} />
              <ConfigDirRows tools={machineLive?.tools ?? null} />
              <NoHarnessNote tools={machineLive?.tools ?? null} />
              {AGENT_TOOL_FIELDS.map((agent) => (
                <ToolRow
                  key={agent}
                  tool={agent}
                  tools={machineLive?.tools ?? null}
                  onShowGuide={() => setInstallGuide(agent)}
                />
              ))}
              <ToolRow
                tool="gh"
                tools={machineLive?.tools ?? null}
                onShowGuide={() => setInstallGuide("gh")}
              />
            </>
          )}
        </CollapsibleSection>

        {project.machine_id != null && (
          <CollapsibleSection
            name="editor-tunnel"
            title="editor tunnel"
            testId="editor-tunnel-section"
            icon={<TunnelIcon className="flex-none" />}
            headerRight={<TunnelStateLabel tunnel={tunnel} />}
          >
            <EditorTunnelRows
              tunnel={tunnel}
              connected={machineConnected}
              showState={false}
              onEnable={onEnableTunnel}
              onRestart={onRestartTunnel}
              onDisable={onDisableTunnel}
            />
          </CollapsibleSection>
        )}

        {project.machine_id != null && (
          <CollapsibleSection
            name="git"
            title="git"
            testId="git-section"
            icon={<GitBranchIcon className="flex-none" />}
            collapsed={gitCollapsed}
            onToggle={onToggleGit}
            headerRight={
              <>
                {repoBranch && (
                  <span
                    data-testid="git-branch"
                    title={repoBranch}
                    className="min-w-0 truncate text-[11px] text-mid"
                  >
                    {repoBranch}
                  </span>
                )}
                <IconButton
                  title={
                    machineConnected
                      ? "Refresh the repo status now"
                      : "The Machine must be connected to refresh"
                  }
                  testId="git-refresh"
                  disabled={!machineConnected}
                  onClick={onRefreshRepo}
                >
                  ↻
                </IconButton>
              </>
            }
          >
            <GitBody view={repoView} />
          </CollapsibleSection>
        )}

        {project.machine_id != null && (
          <CollapsibleSection
            name="github"
            title="github"
            testId="github-section"
            icon={<GithubIcon className="flex-none" />}
            collapsed={githubCollapsed}
            onToggle={onToggleGithub}
          >
            <GithubBody view={repoView} onShowGhGuide={() => setInstallGuide("gh")} />
          </CollapsibleSection>
        )}

        <CollapsibleSection
          name="parcels"
          title="parcels"
          testId="parcels-section"
          icon={<ParcelIcon className="flex-none" />}
          headerRight={
            parcelsWaiting ? (
              <span
                data-testid="parcels-count"
                title={parcelsWaiting}
                className="flex-none text-[10px] tabular-nums text-mid"
              >
                {parcelList.length}
              </span>
            ) : undefined
          }
        >
          <ParcelsBody
            rows={parcelList}
            onDismiss={onDismissParcel}
            onRenderPdf={onRenderParcelPdf}
            renderingParcelId={renderingParcelId}
          />
        </CollapsibleSection>

        {hasTerminals && (
          <CollapsibleSection
            name="claude"
            title={telemetrySectionTitle(telemetryAgent)}
            testId="claude-section"
            icon={<AgentIcon className="flex-none" />}
            accent={modelAccent}
            headerRight={
              telemetry?.model ? (
                <ModelBadge model={telemetry.model} compact className="min-w-0" />
              ) : undefined
            }
          >
            <ClaudeTelemetry telemetry={telemetry} />
          </CollapsibleSection>
        )}
      </div>

      <PanelResizeHandle
        edge="start"
        dragging={dragging}
        onPointerDown={startDrag}
        onReset={reset}
      />

      {installGuide && (
        <InstallGuideModal tool={installGuide} onClose={() => setInstallGuide(null)} />
      )}
    </aside>
  );
}

function CollapsibleSection({
  name,
  title,
  testId,
  icon,
  headerRight,
  accent,
  defaultCollapsed = false,
  collapsed: controlledCollapsed,
  onToggle,
  children,
}: {
  name: string;
  title: string;
  testId: string;
  icon?: React.ReactNode;
  headerRight?: React.ReactNode;
  accent?: string | null;
  defaultCollapsed?: boolean;
  collapsed?: boolean;
  onToggle?: () => void;
  children: React.ReactNode;
}) {
  const internal = useSectionCollapse(name, defaultCollapsed);
  const collapsed = controlledCollapsed ?? internal.collapsed;
  const toggle = onToggle ?? internal.toggle;
  return (
    <div
      data-testid={testId}
      className="flex flex-col border-b border-border"
      style={
        accent
          ? {
              background: `color-mix(in srgb, ${accent} 10%, transparent)`,
              boxShadow: `inset 2px 0 ${accent}`,
            }
          : undefined
      }
    >
      <div
        className={cn(
          "flex items-center gap-1.5 px-4 pt-3.5",
          collapsed ? "pb-3.5" : "pb-2",
        )}
      >
        <button
          type="button"
          onClick={toggle}
          aria-expanded={!collapsed}
          data-testid={`section-toggle-${name}`}
          className="flex min-w-0 flex-1 items-center gap-1.5 text-left text-faint hover:text-dim"
        >
          {icon}
          <span className="text-[10px] uppercase tracking-[.08em]">{title}</span>
        </button>
        {headerRight}
      </div>
      {!collapsed && (
        <div className="flex flex-col gap-[7px] px-4 pb-3.5">{children}</div>
      )}
    </div>
  );
}

function ClaudeTelemetry({ telemetry }: { telemetry: Telemetry | null }) {
  if (telemetry == null) {
    return (
      <span className="text-[11px] text-dim" data-testid="claude-telemetry-empty">
        {NO_TELEMETRY_NOTE}
      </span>
    );
  }

  const limits = telemetry.rate_limits;
  const windows: { label: string; usedPercentage: number; resetsAt?: string | null }[] =
    [];
  for (const [label, window] of [
    ["5-hour limit", limits?.five_hour],
    ["weekly limit", limits?.seven_day],
    ...(limits?.weekly_scoped ?? []).map(
      (scoped) => [`${scoped.label} limit`, scoped] as const,
    ),
  ] as const) {
    if (window?.used_percentage != null) {
      windows.push({
        label,
        usedPercentage: window.used_percentage,
        resetsAt: window.resets_at,
      });
    }
  }

  if (windows.length === 0) {
    return (
      <span className="text-[11px] text-dim" data-testid="claude-limits-empty">
        {NO_LIMITS_NOTE}
      </span>
    );
  }

  return (
    <>
      {windows.map((window) => (
        <WindowBar key={window.label} {...window} />
      ))}
    </>
  );
}

function ParcelsBody({
  rows,
  onDismiss,
  onRenderPdf,
  renderingParcelId,
}: {
  rows: readonly ParcelRow[];
  onDismiss: (parcelId: string) => void;
  onRenderPdf: (request: ParcelPdfRequest) => void;
  renderingParcelId: string | null;
}) {
  if (rows.length === 0) {
    return (
      <span className="text-[11px] text-dim" data-testid="parcels-empty">
        Nothing waiting.
      </span>
    );
  }
  return (
    <>
      {rows.map((row) => (
        <ParcelRowView
          key={row.id}
          row={row}
          onDismiss={onDismiss}
          onRenderPdf={onRenderPdf}
          rendering={row.id === renderingParcelId}
        />
      ))}
    </>
  );
}

function ParcelRowView({
  row,
  onDismiss,
  onRenderPdf,
  rendering,
}: {
  row: ParcelRow;
  onDismiss: (parcelId: string) => void;
  onRenderPdf: (request: ParcelPdfRequest) => void;
  rendering: boolean;
}) {
  const pdf = row.pdf;
  return (
    <div className="flex items-center gap-1.5" data-testid="parcel-row">
      <a
        href={row.href}
        title={row.title}
        data-testid="parcel-download"
        className="flex min-w-0 flex-1 items-center gap-1.5 text-[11px] text-mid hover:text-bright"
      >
        <span className="min-w-0 flex-1 truncate">{row.filename}</span>
        <span className="flex-none tabular-nums text-faint">{row.size}</span>
        {row.age && <span className="flex-none text-faint">{row.age}</span>}
      </a>
      {pdf && (
        <IconButton
          title={`Render ${row.filename} as a PDF`}
          testId="parcel-pdf"
          className="w-auto min-w-[30px] px-1"
          disabled={rendering}
          onClick={() => onRenderPdf(pdf)}
        >
          {rendering ? <MarkSpinner /> : "PDF"}
        </IconButton>
      )}
      <IconButton
        title={`Dismiss ${row.filename}`}
        testId="parcel-dismiss"
        onClick={() => onDismiss(row.id)}
      >
        ✕
      </IconButton>
    </div>
  );
}

function GitBody({ view }: { view: GithubView }) {
  switch (view.kind) {
    case "unlinked":
      return null;
    case "loading":
      return (
        <div
          className="flex items-center gap-1.5 text-[11px] text-dim"
          data-testid="git-loading"
        >
          <MarkSpinner /> reading repo…
        </div>
      );
    case "unsupported":
      return (
        <Row label="repo">
          <span
            className="text-dim"
            data-testid="git-unsupported"
            title="This Outpost predates repo status — upgrade it in the machine section above."
          >
            Outpost needs upgrade
          </span>
        </Row>
      );
    case "error":
      return (
        <div className="flex items-center gap-1.5">
          <span className="flex-none text-[10px] uppercase tracking-[.08em] text-faint">
            repo
          </span>
          <span
            className="min-w-0 flex-1 truncate text-right text-[11px] text-attention"
            data-testid="git-error"
            title={view.message}
          >
            {view.message}
          </span>
        </div>
      );
    case "offline":
      return (
        <span className="text-[11px] text-dim" data-testid="git-offline">
          Machine offline — no cached reading.
        </span>
      );
    case "not-repo":
      return (
        <>
          <span className="text-[11px] text-dim" data-testid="git-not-repo">
            not a git repository
          </span>
          <StaleNote stale={view.stale} />
        </>
      );
    case "repo":
      return <GitFacts git={view.git} stale={view.stale} />;
  }
}

function GitFacts({ git, stale }: { git: RepoGit; stale: string | null }) {
  const vsLine = vsDefaultLine(git);
  return (
    <>
      <Row label="branch">{branchLabel(git.branch, git.head)}</Row>
      {git.uncommitted && (
        <Row label="uncommitted">
          <span data-testid="git-uncommitted">{diffStat(git.uncommitted)}</span>
        </Row>
      )}
      {vsLine && (
        <span className="text-[11px] text-mid" data-testid="git-vs-default">
          {vsLine}
        </span>
      )}
      <StaleNote stale={stale} />
    </>
  );
}

function GithubBody({
  view,
  onShowGhGuide,
}: {
  view: GithubView;
  onShowGhGuide: () => void;
}) {
  if (view.kind !== "repo") {
    const note = githubIdleNote(view.kind);
    if (!note) return null;
    return (
      <span className="text-[11px] text-dim" data-testid="github-idle">
        {note}
      </span>
    );
  }
  return (
    <GithubTier
      github={view.github}
      githubRepo={view.git.github_repo ?? null}
      onShowGhGuide={onShowGhGuide}
    />
  );
}

function githubIdleNote(kind: Exclude<GithubView["kind"], "repo">): string | null {
  switch (kind) {
    case "loading":
      return "reading…";
    case "offline":
      return "Machine offline";
    case "not-repo":
      return "no repository";
    case "unsupported":
      return "Outpost needs upgrade";
    case "error":
      return "unavailable";
    case "unlinked":
      return null;
  }
}

function GithubTier({
  github,
  githubRepo,
  onShowGhGuide,
}: {
  github: RepoGithub | null;
  githubRepo: string | null;
  onShowGhGuide: () => void;
}) {
  const block = githubBlock(github);
  switch (block.kind) {
    case "none":
      return (
        <span className="text-[11px] text-dim" data-testid="github-none">
          not a GitHub remote
        </span>
      );
    case "gh_missing":
      return <GhHint hint="gh not installed" onShowGhGuide={onShowGhGuide} />;
    case "gh_unauthenticated":
      return (
        <GhHint
          hint={
            <>
              run <code className="text-mid">gh auth login</code>
            </>
          }
          onShowGhGuide={onShowGhGuide}
        />
      );
    case "error":
      return (
        <Row label="github">
          <span
            className="text-dim"
            data-testid="github-gh-error"
            title={block.message}
          >
            gh error
          </span>
        </Row>
      );
    case "ok":
      return (
        <>
          <PrRow pr={block.github.pr} />
          {githubRepo && <LinksRow github={block.github} githubRepo={githubRepo} />}
        </>
      );
  }
}

function GhHint({
  hint,
  onShowGhGuide,
}: {
  hint: ReactNode;
  onShowGhGuide: () => void;
}) {
  return (
    <Row
      label="github"
      buttons={
        <IconButton
          title="How to install and sign in to gh"
          testId="github-gh-info"
          onClick={onShowGhGuide}
        >
          ⓘ
        </IconButton>
      }
    >
      <span className="text-attention" data-testid="github-gh-hint">
        {hint}
      </span>
    </Row>
  );
}

function PrRow({ pr }: { pr: RepoPr | null | undefined }) {
  if (!pr) {
    return (
      <Row label="pr">
        <span className="text-dim" data-testid="github-no-pr">
          no PR for this branch
        </span>
      </Row>
    );
  }
  const checks = checksIndicator(pr.checks);
  return (
    <div className="flex items-center gap-1.5" data-testid="github-pr">
      <span className="flex-none text-[10px] uppercase tracking-[.08em] text-faint">
        pr
      </span>
      <span className="flex-none text-[11px] tabular-nums text-mid">#{pr.number}</span>
      <span className={cn("flex-none text-[10px]", prStateColor(pr.state))}>
        {pr.state.toLowerCase()}
      </span>
      <span
        className="min-w-0 flex-1 truncate text-right text-[11px] text-mid"
        title={pr.title}
      >
        {pr.title}
      </span>
      {checks && (
        <span
          role="img"
          aria-label={checks.word}
          className={cn("flex-none text-[11px] leading-none", checksColor(checks.tone))}
          title={checks.word}
        >
          {checks.glyph}
        </span>
      )}
      <ExternalLink href={pr.url} title="Open the pull request on GitHub" />
    </div>
  );
}

function LinksRow({ github, githubRepo }: { github: RepoGithub; githubRepo: string }) {
  const links = githubLinks(githubRepo);
  return (
    <div className="flex items-center gap-1.5" data-testid="github-links">
      <ExternalLink href={links.repo} title="Open the repository on GitHub">
        {githubRepo}
      </ExternalLink>
      <span className="flex-1" />
      <span className="flex-none text-[11px] text-dim">
        <ExternalLink href={links.pulls} title="Open pull requests on GitHub">
          {github.open_prs ?? "—"} PRs
        </ExternalLink>
        {" · "}
        <ExternalLink href={links.issues} title="Open issues on GitHub">
          {github.open_issues ?? "—"} issues
        </ExternalLink>
      </span>
    </div>
  );
}

function StaleNote({ stale }: { stale: string | null }) {
  if (!stale) return null;
  return (
    <span className="text-[10px] text-faint" data-testid="github-stale">
      as of {relativeTime(stale)}
    </span>
  );
}

function ExternalLink({
  href,
  title,
  children,
}: {
  href: string;
  title: string;
  children?: ReactNode;
}) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      title={title}
      className="inline-flex max-w-full items-center gap-0.5 truncate text-[11px] text-mid hover:text-bright"
    >
      {children}
      <span aria-hidden="true" className="flex-none">
        ↗
      </span>
    </a>
  );
}

function prStateColor(state: string): string {
  switch (state.toUpperCase()) {
    case "OPEN":
      return "text-ok";
    case "MERGED":
      return "text-mid";
    default:
      return "text-dim";
  }
}

function checksColor(tone: "ok" | "attention" | "dim"): string {
  return tone === "ok"
    ? "text-ok"
    : tone === "attention"
      ? "text-attention"
      : "text-dim";
}
