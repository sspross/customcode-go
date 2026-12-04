import type { UseMutateFunction } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useState } from "react";
import type { EditorTunnel, Machine, MachineEnrollment } from "@/api/types";
import { Button } from "@/components/ui/button";
import { CopyButton } from "@/components/ui/command-row";
import { Input } from "@/components/ui/input";
import { NETWORK_DOCS_URL } from "@/lib/docs";
import { cn } from "@/lib/utils";
import {
  useDisableEditorTunnel,
  useEnableEditorTunnel,
  useRestartEditorTunnel,
} from "@/queries/use-editor-tunnel";
import {
  useCreateMachine,
  useMachines,
  useMintEnrollToken,
} from "@/queries/use-machines";
import { useProjects } from "@/queries/use-projects";
import { useStatus } from "@/queries/use-status";
import { tunnelView } from "@/workspace/editor-tunnel";
import { MachineIcon } from "@/workspace/icons";
import { InstallGuideModal, type InstallTool } from "@/workspace/install-guide-modal";
import {
  ConfigDirRows,
  ConnectionRow,
  EditorTunnelRows,
  NoHarnessNote,
  OsUpdatesRow,
  OutpostRow,
  ToolRow,
} from "@/workspace/machine-rows";
import {
  AGENT_TOOL_FIELDS,
  connectionLabel,
  formatRtt,
  liveMachine,
  type MachineLive,
} from "@/workspace/machine-status";
import { MarkSpinner } from "@/workspace/mark-spinner";
import { Row } from "@/workspace/rows";
import { envErrorMessage } from "@/workspace/rucksack-editor";

interface MachineViewProps {
  machineId: number | "new";
  onNavigateProject: (projectId: number) => void;
  onRemoveMachine: (machine: Machine) => void;
  onUpgradeMachine: (machine: Machine) => void;
}

export function MachineView({ machineId, ...rest }: MachineViewProps) {
  const { data: machines } = useMachines();
  const machine =
    machineId === "new"
      ? null
      : (machines?.find((candidate) => candidate.id === machineId) ?? null);

  if (machineId !== "new" && machines != null && machine == null) {
    return <MachineGone />;
  }

  const key = typeof machineId === "number" ? String(machineId) : "new";
  return machine?.enrolled ? (
    <MachineDashboard key={key} machine={machine} {...rest} />
  ) : (
    <MachineSetup key={key} machine={machine} {...rest} />
  );
}

function MachineGone() {
  return (
    <ViewShell title="Machine removed" color="">
      <p className="text-[11px] leading-relaxed text-dim" data-testid="machine-gone">
        This Machine no longer exists — it was removed. Pick a Project from the sidebar,
        or press Escape to return to where you were.
      </p>
    </ViewShell>
  );
}

function ViewShell({
  title,
  color,
  status,
  children,
}: {
  title: string;
  color: string;
  status?: ReactNode;
  children: ReactNode;
}) {
  const tint = color || undefined;
  return (
    <div data-testid="machine-view" className="flex min-h-0 flex-1 flex-col">
      <header className="flex h-[38px] flex-none items-center gap-2 border-b border-border px-3">
        <MachineIcon
          filled={Boolean(tint)}
          className={cn("flex-none", !tint && "text-faint")}
          style={tint ? { color: tint } : undefined}
        />
        <span
          className={cn("min-w-0 truncate text-xs", !tint && "text-bright")}
          style={tint ? { color: tint } : undefined}
        >
          {title}
        </span>
        <div className="min-w-0 flex-1" />
        {status}
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto flex w-full max-w-[560px] flex-col gap-4 px-6 py-6">
          {children}
        </div>
      </div>
    </div>
  );
}

function MachineSetup({ machine }: { machine: Machine | null }) {
  const [createdId, setCreatedId] = useState<number | null>(machine?.id ?? null);
  const [machineName, setMachineName] = useState<string>(machine?.name ?? "");
  const [enrollment, setEnrollment] = useState<MachineEnrollment | null>(null);

  const { data: status } = useStatus();

  const currentId = createdId;
  const live = liveMachine(
    machine,
    currentId != null ? status?.machines[String(currentId)] : null,
  );
  const connected = live?.connected ?? false;
  const tunnel = currentId != null ? status?.tunnels[String(currentId)] : undefined;

  const title = machine ? `${machine.name} · setup` : "New Machine";

  return (
    <ViewShell
      title={title}
      color={machine?.color ?? ""}
      status={
        currentId != null ? (
          <span
            className={cn("flex-none text-[11px]", connected ? "text-ok" : "text-dim")}
            data-testid="machine-view-connection"
          >
            {connectionLabel(live, (machine?.enrolled ?? false) || connected)}
          </span>
        ) : undefined
      }
    >
      <Step label="1 · install the outpost">
        <InstallStep
          machineId={currentId}
          machineName={machineName}
          enrollment={enrollment}
          onCreated={(created) => {
            setCreatedId(created.machine_id);
            setMachineName(created.name);
            setEnrollment(created);
          }}
          onMinted={setEnrollment}
        />
      </Step>

      <Step label="2 · dial home">
        {currentId == null ? (
          <span className="text-[11px] text-dim">—</span>
        ) : connected ? (
          <span className="text-[11px] text-ok" data-testid="enroll-connected">
            connected ✓
            {formatRtt(live?.rtt_ms ?? null)
              ? ` · ${formatRtt(live?.rtt_ms ?? null)}`
              : ""}
          </span>
        ) : (
          <DialHomeWaiting testId="enroll-waiting" />
        )}
        <p className="text-[11px] leading-relaxed text-dim">
          If the installer printed a sudo command (enable-linger), run it once — the
          Outpost survives logout only after that.
        </p>
      </Step>

      <Step label="3 · the config dirs">
        <ConfigDirRows tools={live?.tools ?? null} />
        <p className="text-[11px] leading-relaxed text-dim">
          One Config Dir per Harness, and both land by themselves: a connecting Outpost
          reports what it holds and is sent the current one wherever they differ.
        </p>
      </Step>

      <Step label="4 · editor tunnel (optional)">
        {currentId == null ? (
          <span className="text-[11px] text-dim">—</span>
        ) : (
          <>
            <EditorTunnelControl
              machineId={currentId}
              tunnel={tunnel}
              connected={connected}
            />
            {!connected && <DialHomeWaiting testId="enroll-tunnel-waiting" />}
            {tunnelView(tunnel).kind === "running" && (
              <span className="text-[11px] text-ok" data-testid="enroll-tunnel-done">
                done ✓ · ⌘O opens a Project on this Machine in your own VS Code
              </span>
            )}
          </>
        )}
        <p className="text-[11px] leading-relaxed text-dim">
          Enabling installs Microsoft's VS Code CLI on the Machine and asks you to log
          in with GitHub once, so ⌘O opens a Project here in your own editor. Skipping
          costs nothing — nothing else on this checklist waits for it.
        </p>
      </Step>
    </ViewShell>
  );
}

function DialHomeWaiting({ testId }: { testId: string }) {
  return (
    <span
      className="flex items-center gap-1.5 text-[11px] text-dim"
      data-testid={testId}
    >
      waiting for the outpost to dial home <MarkSpinner />
    </span>
  );
}

function InstallStep({
  machineId,
  machineName,
  enrollment,
  onCreated,
  onMinted,
}: {
  machineId: number | null;
  machineName: string;
  enrollment: MachineEnrollment | null;
  onCreated: (enrollment: MachineEnrollment) => void;
  onMinted: (enrollment: MachineEnrollment) => void;
}) {
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const { mutate: createMachine, isPending: creating } = useCreateMachine();
  const { mutate: mintToken, isPending: minting } = useMintEnrollToken();

  if (machineId == null) {
    const submit = (event: FormEvent) => {
      event.preventDefault();
      if (!name.trim()) {
        setError("Give the Machine a name.");
        return;
      }
      setError(null);
      createMachine(
        { name: name.trim() },
        {
          onSuccess: onCreated,
          onError: (err) =>
            setError(envErrorMessage(err, "Could not add the Machine — try again.")),
        },
      );
    };
    return (
      <form onSubmit={submit} className="flex flex-col gap-1.5">
        <div className="flex items-center gap-2">
          <Input
            value={name}
            aria-label="Machine name"
            placeholder="atcomp"
            onChange={(event) => setName(event.target.value)}
            autoFocus
            className="min-w-0 flex-1"
          />
          <Button variant="primary" type="submit" disabled={creating}>
            {creating ? <MarkSpinner /> : "Create"}
          </Button>
        </div>
        {error && <span className="text-[11px] text-danger">{error}</span>}
      </form>
    );
  }

  const mint = () =>
    mintToken(machineId, {
      onSuccess: onMinted,
      onError: (err) =>
        setError(envErrorMessage(err, "Could not mint a token — try again.")),
    });

  return (
    <div className="flex flex-col gap-1.5">
      {enrollment ? (
        <>
          <InstallCommand enrollment={enrollment} />
          <span className="text-[11px] text-dim">
            Run on {machineName || "the host"}. The token inside is single-use and
            expires in 15 minutes —{" "}
            <MintLink minting={minting} onMint={mint} label="mint a new one" /> for a
            re-run.
          </span>
        </>
      ) : (
        <span className="text-[11px] text-dim">
          <MintLink minting={minting} onMint={mint} label="mint a new token" /> to get
          the install one-liner (each token is single-use, 15-minute TTL; a re-enroll
          supersedes the old install).
        </span>
      )}
      {error && <span className="text-[11px] text-danger">{error}</span>}
    </div>
  );
}

function InstallCommand({ enrollment }: { enrollment: MachineEnrollment }) {
  return (
    <>
      <div className="flex items-start gap-1.5">
        <pre
          data-testid="install-command"
          className="min-w-0 flex-1 overflow-auto rounded-md border border-border bg-well px-2.5 py-2 text-[11px] leading-relaxed whitespace-pre-wrap break-all text-mid"
        >
          {enrollment.install_command}
        </pre>
        <CopyButton text={enrollment.install_command} testId="copy-install" />
      </div>
      {enrollment.this_machine_only && (
        <span
          className="text-[11px] leading-relaxed text-mid"
          data-testid="install-this-machine-only"
        >
          The server's URL is localhost, so this command works on this machine only. For
          a Machine elsewhere, give the server a URL it can reach:{" "}
          <a
            href={NETWORK_DOCS_URL}
            target="_blank"
            rel="noreferrer"
            className="text-mid underline decoration-edge underline-offset-2 hover:text-bright"
          >
            the three ways to reach the server
          </a>
          .
        </span>
      )}
    </>
  );
}

function MintLink({
  minting,
  onMint,
  label,
}: {
  minting: boolean;
  onMint: () => void;
  label: string;
}) {
  return (
    <button
      type="button"
      data-testid="mint-token"
      disabled={minting}
      onClick={onMint}
      className="text-mid underline decoration-edge underline-offset-2 hover:text-bright disabled:opacity-60"
    >
      {minting ? "minting…" : label}
    </button>
  );
}

function ProjectList({
  machineId,
  onNavigateProject,
}: {
  machineId: number;
  onNavigateProject: (projectId: number) => void;
}) {
  const { data: projects } = useProjects();
  const onThisMachine = (projects ?? []).filter((p) => p.machine_id === machineId);

  if (onThisMachine.length === 0) {
    return (
      <span className="text-[11px] text-dim" data-testid="machine-no-projects">
        No Projects on this Machine yet — add one from the sidebar.
      </span>
    );
  }

  return (
    <div className="flex flex-col gap-1">
      {onThisMachine.map((project) => (
        <button
          key={project.id}
          type="button"
          data-testid={`open-project-${project.id}`}
          onClick={() => onNavigateProject(project.id)}
          className="flex items-center gap-1.5 rounded-md px-1.5 py-1 text-left hover:bg-hover"
        >
          <span className="min-w-0 flex-1 truncate text-[11px] text-mid">
            {project.name}
          </span>
          <span className="flex-none text-[11px] text-faint">›</span>
        </button>
      ))}
    </div>
  );
}

function Step({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5 border-b border-border pb-4 last:border-b-0">
      <span className="text-[10px] uppercase tracking-[.08em] text-faint">{label}</span>
      {children}
    </div>
  );
}

function MachineDashboard({
  machine,
  onNavigateProject,
  onRemoveMachine,
  onUpgradeMachine,
}: {
  machine: Machine;
} & Pick<
  MachineViewProps,
  "onNavigateProject" | "onRemoveMachine" | "onUpgradeMachine"
>) {
  const { data: status } = useStatus();

  const live = liveMachine(machine, status?.machines[String(machine.id)]);
  const serverOutpostHash = status?.outpost_hash ?? null;

  const [installGuide, setInstallGuide] = useState<InstallTool | null>(null);

  return (
    <ViewShell
      title={machine.name}
      color={machine.color}
      status={<ConnectionCaption live={live} enrolled={machine.enrolled} />}
    >
      <Section title="identity">
        <Row label="name">{machine.name}</Row>
        <Row label="hostname">
          {machine.hostname ? machine.hostname : <span className="text-dim">—</span>}
        </Row>
      </Section>

      <Section title="status">
        <ConnectionRow machine={machine} live={live} />
        <OutpostRow
          live={live}
          serverOutpostHash={serverOutpostHash}
          onUpgrade={() => onUpgradeMachine(machine)}
        />
        <OsUpdatesRow osUpdates={status?.os_updates[String(machine.id)]} />
        <NoHarnessNote tools={live?.tools ?? null} />
        {AGENT_TOOL_FIELDS.map((agent) => (
          <ToolRow
            key={agent}
            tool={agent}
            tools={live?.tools ?? null}
            onShowGuide={() => setInstallGuide(agent)}
          />
        ))}
        <ToolRow
          tool="gh"
          tools={live?.tools ?? null}
          onShowGuide={() => setInstallGuide("gh")}
        />
        <ConfigDirRows tools={live?.tools ?? null} />
      </Section>

      <Section title="editor">
        <EditorTunnelControl
          machineId={machine.id}
          tunnel={status?.tunnels[String(machine.id)]}
          connected={live?.connected ?? false}
        />
        <span className="text-[11px] leading-relaxed text-dim">
          A VS Code Remote Tunnel run by this Machine's Outpost: with it up, ⌘O opens a
          Project here in your own desktop VS Code. Disabling removes everything the
          enable created — the service, the tunnel registration and the login.
        </span>
        {!live?.connected && (
          <span
            className="text-[11px] leading-relaxed text-dim"
            data-testid="machine-editor-disconnected"
          >
            Neither control works while the Outpost is disconnected: enabling and
            disabling are messages to it.
          </span>
        )}
      </Section>

      <Section title="projects">
        <ProjectList machineId={machine.id} onNavigateProject={onNavigateProject} />
      </Section>

      <Section title="setup">
        <ReEnrollRow machine={machine} />
        <div className="flex items-center gap-2 pt-1">
          <span className="min-w-0 flex-1 text-[11px] text-dim">
            Remove this Machine from customcode (the confirm names what still points at
            it).
          </span>
          <Button variant="danger" onClick={() => onRemoveMachine(machine)}>
            Remove
          </Button>
        </div>
      </Section>

      {installGuide && (
        <InstallGuideModal tool={installGuide} onClose={() => setInstallGuide(null)} />
      )}
    </ViewShell>
  );
}

function ConnectionCaption({
  live,
  enrolled,
}: {
  live: MachineLive | null;
  enrolled: boolean;
}) {
  return (
    <span
      className={cn("flex-none text-[11px]", live?.connected ? "text-ok" : "text-dim")}
      data-testid="machine-view-connection"
    >
      {connectionLabel(live, enrolled)}
    </span>
  );
}

function ReEnrollRow({ machine }: { machine: Machine }) {
  const { mutate: mintToken, isPending: minting } = useMintEnrollToken();
  const [enrollment, setEnrollment] = useState<MachineEnrollment | null>(null);
  const [error, setError] = useState<string | null>(null);

  const mint = () =>
    mintToken(machine.id, {
      onSuccess: setEnrollment,
      onError: (err) =>
        setError(envErrorMessage(err, "Could not mint a token — try again.")),
    });

  return (
    <div className="flex flex-col gap-1.5">
      {enrollment ? (
        <>
          <InstallCommand enrollment={enrollment} />
          <span className="text-[11px] text-dim">
            Run on {machine.name || "the host"}. Single-use, 15-minute TTL — a re-enroll
            supersedes the old install.
          </span>
        </>
      ) : (
        <div className="flex items-center gap-2">
          <span className="min-w-0 flex-1 text-[11px] text-dim">
            Re-enroll after a rebuild, or to move the Outpost to a new host — mints a
            fresh install one-liner.
          </span>
          <Button
            variant="primary"
            data-testid="re-enroll"
            disabled={minting}
            onClick={mint}
          >
            {minting ? <MarkSpinner /> : "Re-enroll"}
          </Button>
        </div>
      )}
      {error && <span className="text-[11px] text-danger">{error}</span>}
    </div>
  );
}

function EditorTunnelControl({
  machineId,
  tunnel,
  connected,
}: {
  machineId: number;
  tunnel: EditorTunnel | undefined;
  connected: boolean;
}) {
  const { mutate: enableTunnel } = useEnableEditorTunnel();
  const { mutate: restartTunnel } = useRestartEditorTunnel();
  const { mutate: disableTunnel } = useDisableEditorTunnel();
  const [error, setError] = useState<string | null>(null);

  const fire = (mutate: UseMutateFunction<void, Error, number>) => {
    setError(null);
    mutate(machineId, { onError: (err) => setError(err.message) });
  };

  return (
    <>
      <EditorTunnelRows
        tunnel={tunnel}
        connected={connected}
        showState
        onEnable={() => fire(enableTunnel)}
        onRestart={() => fire(restartTunnel)}
        onDisable={() => fire(disableTunnel)}
      />
      {error && (
        <span
          className="text-[11px] text-danger"
          data-testid="machine-tunnel-action-error"
        >
          {error}
        </span>
      )}
    </>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-2 border-b border-border pb-4 last:border-b-0">
      <span className="text-[10px] uppercase tracking-[.08em] text-faint">{title}</span>
      <div className="flex flex-col gap-[7px]">{children}</div>
    </div>
  );
}
