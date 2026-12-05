import type {
  EditorTunnel,
  Machine,
  OsUpdates,
  OutpostUpgradeFailure,
  Tools,
} from "@/api/types";
import { IconButton } from "@/components/ui/icon-button";
import { HARNESSES_DOCS_URL, OUTBOUND_DOCS_URL } from "@/lib/docs";
import { relativeTime } from "@/lib/relative-time";
import { HARNESS_SECTIONS, type HarnessSection } from "@/workspace/config-section";
import {
  type TunnelAction,
  tunnelActions,
  tunnelView,
  verificationUrlLabel,
} from "@/workspace/editor-tunnel";
import {
  configDirCheck,
  configDirLabel,
  connectionLabel,
  type MachineLive,
  noHarnessFound,
  OS_UPDATES_TIP_SOURCE,
  osUpdatesTip,
  outpostPlatform,
  type ToolField,
  toolCheck,
  toolLabel,
} from "@/workspace/machine-status";
import { Row } from "@/workspace/rows";

export function ConnectionRow({
  machine,
  live,
}: {
  machine: Machine | null;
  live: MachineLive | null;
}) {
  const enrolled = machine?.enrolled ?? true;
  const label = connectionLabel(live, enrolled);
  const lastSeen =
    !live?.connected && enrolled ? relativeTime(machine?.last_seen_at) : "";
  return (
    <Row label="connection">
      <span
        className={live?.connected ? "text-ok" : "text-dim"}
        data-testid="machine-connection"
      >
        {label}
        {lastSeen ? ` · last seen ${lastSeen}` : ""}
        {live?.outpost.reenroll_needed && (
          <>
            {" · "}
            <span
              className="text-attention"
              data-testid="machine-reenroll-needed"
              title="The server's URL changed while this Machine was offline, so its Outpost still dials the old one. Re-enroll it below."
            >
              re-enroll
            </span>
          </>
        )}
      </span>
    </Row>
  );
}

export function OutpostRow({
  live,
  onUpgrade,
}: {
  live: MachineLive | null;
  onUpgrade: () => void;
}) {
  const state = live?.outpost.state ?? "unknown";
  const version = live?.outpost.version ? ` · ${live.outpost.version}` : "";
  return (
    <Row
      label="outpost"
      buttons={
        <IconButton
          title={
            live?.connected
              ? "Upgrade the Outpost on this Machine (its shells end with the restart)"
              : "The Outpost must be connected to upgrade"
          }
          testId="machine-upgrade"
          disabled={!live?.connected}
          onClick={onUpgrade}
        >
          ↑
        </IconButton>
      }
    >
      <span data-testid="machine-outpost">
        {state === "current" ? (
          <span className="text-mid">current{version}</span>
        ) : state === "outdated" ? (
          <span
            className="text-attention"
            title="This Outpost's version differs from the server's. Upgrading restarts it and ends the shells running on this Machine."
          >
            outdated{version}
          </span>
        ) : (
          <span
            className="text-dim"
            title="This Machine's Outpost has not connected yet, so its version is not known."
          >
            unknown
          </span>
        )}
      </span>
    </Row>
  );
}

export function OutpostUpgradeFailureRow({
  failure,
}: {
  failure: OutpostUpgradeFailure | undefined;
}) {
  if (!failure) return null;
  return (
    <Row label="upgrade">
      <span
        className="text-danger"
        title="The Outpost reported this when it last tried to upgrade. It keeps running its current build. Press Upgrade to try again."
        data-testid="machine-upgrade-failure"
      >
        upgrade to {failure.version} failed: {failure.error}
      </span>
    </Row>
  );
}

function HashValue({
  hash,
  title,
  testId,
}: {
  hash: string;
  title: string;
  testId: string;
}) {
  return (
    <span
      className={hash ? "select-all font-mono text-mid" : "text-dim"}
      title={title}
      data-testid={testId}
    >
      {hash || "—"}
    </span>
  );
}

export function OutpostHashRows({ live }: { live: MachineLive | null }) {
  const platform = live ? outpostPlatform(live.outpost) : null;
  return (
    <>
      <Row label="outpost platform">
        <span
          className={platform ? "text-mid" : "text-dim"}
          data-testid="machine-outpost-platform"
        >
          {platform ?? "—"}
        </span>
      </Row>
      <Row label="outpost sha-256">
        <HashValue
          hash={live?.outpost.hash ?? ""}
          title="SHA-256 of the Outpost binary running on this Machine, as it reported it. Compare it with the release's checksums file."
          testId="machine-outpost-hash"
        />
      </Row>
      <Row label="server's build sha-256">
        <HashValue
          hash={live?.outpost.offered_hash ?? ""}
          title="SHA-256 of the Outpost build this server hands a Machine of that platform, on install and on upgrade."
          testId="machine-outpost-offered-hash"
        />
      </Row>
    </>
  );
}

export function OsUpdatesRow({ osUpdates }: { osUpdates: OsUpdates | undefined }) {
  const tip = osUpdatesTip(osUpdates);
  if (tip === null) return null;
  return (
    <Row label="tip">
      <span
        className="text-attention"
        title={OS_UPDATES_TIP_SOURCE}
        data-testid="machine-os-updates"
      >
        {tip}
      </span>
    </Row>
  );
}

export function OsUpdatesMarker({ osUpdates }: { osUpdates: OsUpdates | undefined }) {
  const tip = osUpdatesTip(osUpdates);
  if (tip === null) return null;
  return (
    <span
      className="flex-none text-[10px] leading-none text-attention"
      title={`Tip: ${tip}`}
      data-testid="machine-os-updates-warning"
    >
      ⚠
    </span>
  );
}

export function ToolRow({
  tool,
  tools,
  onShowGuide,
}: {
  tool: ToolField;
  tools: Tools | null;
  onShowGuide: () => void;
}) {
  const check = toolCheck(tools, tool);
  const label = toolLabel(tool);
  return (
    <Row
      label={label}
      buttons={
        <IconButton
          title={`How to install ${label}`}
          testId={`machine-tool-${tool}-info`}
          onClick={onShowGuide}
        >
          ⓘ
        </IconButton>
      }
    >
      <span data-testid={`machine-tool-${tool}`}>
        {check.kind === "installed" ? (
          <span className="text-mid">{check.version}</span>
        ) : check.kind === "missing" ? (
          <span className="text-dim">not installed</span>
        ) : (
          <span className="text-dim">—</span>
        )}
      </span>
    </Row>
  );
}

export function NoHarnessNote({ tools }: { tools: Tools | null }) {
  if (!noHarnessFound(tools)) return null;
  return (
    <span
      className="text-[11px] leading-relaxed text-attention"
      data-testid="machine-no-harness"
    >
      no Harness found: a Terminal opens as a plain shell. See{" "}
      <a
        href={HARNESSES_DOCS_URL}
        target="_blank"
        rel="noreferrer"
        className="underline decoration-edge underline-offset-2 hover:text-bright"
      >
        the per-Harness table
      </a>{" "}
      for what to install.
    </span>
  );
}

export function ConfigDirRow({
  harness,
  tools,
}: {
  harness: HarnessSection;
  tools: Tools | null;
}) {
  const check = configDirCheck(tools, harness);
  return (
    <Row label={configDirLabel(harness)}>
      <span data-testid={`machine-tool-config-dir-${harness}`}>
        {check.kind === "current" ? (
          <span className="text-mid">current</span>
        ) : check.kind === "failed" ? (
          <span
            className="text-danger"
            data-testid={`machine-config-dir-error-${harness}`}
            title={check.error}
          >
            failed · {check.error}
          </span>
        ) : check.kind === "pending" ? (
          <span
            className="text-attention"
            title="The Outpost has not applied this Config Dir yet, and this Machine takes no new Terminals until it does. The reconcile runs when its Outpost connects; if the outpost row above reads outdated, press Upgrade."
          >
            not applied yet
          </span>
        ) : (
          <span className="text-dim">—</span>
        )}
      </span>
    </Row>
  );
}

export function ConfigDirRows({ tools }: { tools: Tools | null }) {
  return (
    <>
      {HARNESS_SECTIONS.map((harness) => (
        <ConfigDirRow key={harness} harness={harness} tools={tools} />
      ))}
    </>
  );
}

const ACTION_TITLES: Record<TunnelAction, string> = {
  enable:
    "Enable the editor tunnel: the Outpost downloads Microsoft's code CLI, asks you to log in with GitHub once, and registers the tunnel as a service",
  restart:
    "Restart the editor tunnel: the Outpost re-installs the service under the same name, keeping the GitHub login. Try this when VS Code cannot find the tunnel",
  retry:
    "Retry the editor tunnel: the Outpost runs the enable flow again, with a fresh device code",
  disable:
    "Disable the editor tunnel: the Outpost removes the service, the tunnel registration, the login and the downloaded CLI",
};

export function TunnelStateLabel({
  tunnel,
}: {
  tunnel: EditorTunnel | null | undefined;
}) {
  const view = tunnelView(tunnel);
  return (
    <span data-testid="machine-tunnel" className="flex-none text-[11px]">
      {view.kind === "off" ? (
        <span className="text-dim">off</span>
      ) : view.kind === "pending" ? (
        <span
          className="text-dim"
          title="The tunnel is enabled, but this Machine's Outpost has reported nothing about it since the server started. If the outpost row reads outdated, press Upgrade."
        >
          no report yet
        </span>
      ) : view.kind === "installing" ? (
        <span className="text-mid">installing…</span>
      ) : view.kind === "awaiting_login" ? (
        <span className="text-attention">awaiting login</span>
      ) : view.kind === "running" ? (
        <span className="text-ok" title="Press ⌘O on a Project to open it in VS Code">
          running
        </span>
      ) : view.kind === "failed" ? (
        <span className="text-danger">failed</span>
      ) : (
        <span className="text-dim">—</span>
      )}
    </span>
  );
}

export function EditorTunnelRows({
  tunnel,
  connected,
  showState,
  onEnable,
  onRestart,
  onDisable,
}: {
  tunnel: EditorTunnel | null | undefined;
  connected: boolean;
  showState: boolean;
  onEnable: () => void;
  onRestart: () => void;
  onDisable: () => void;
}) {
  const view = tunnelView(tunnel);
  const actions = tunnelActions(tunnel);
  return (
    <>
      {showState && (
        <Row label="state">
          <TunnelStateLabel tunnel={tunnel} />
        </Row>
      )}
      {tunnel?.enabled && tunnel.name && (
        <Row label="name">
          <span className="select-all text-mid" data-testid="machine-tunnel-name">
            {tunnel.name}
          </span>
        </Row>
      )}
      {view.kind === "awaiting_login" && (
        <Row label="login">
          <span className="text-attention" data-testid="machine-tunnel-login">
            <code className="select-all font-mono text-bright">{view.deviceCode}</code>
            {view.verificationUrl && (
              <>
                {" "}
                at{" "}
                <a
                  href={view.verificationUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="underline hover:text-bright"
                >
                  {verificationUrlLabel(view.verificationUrl)}
                </a>
              </>
            )}
          </span>
        </Row>
      )}
      {view.kind === "failed" && (
        <span
          className="break-words text-[11px] text-danger"
          data-testid="machine-tunnel-error"
        >
          {view.error}
        </span>
      )}
      {actions.includes("enable") && (
        <span
          className="text-[11px] leading-relaxed text-mid"
          data-testid="machine-tunnel-disclosure"
        >
          Enabling downloads Microsoft's <code className="font-mono">code</code> CLI to
          this Machine from update.code.visualstudio.com, unless the Machine already has
          it, and asks you to log in with GitHub once. Nothing is fetched before you
          press enable. See{" "}
          <a
            href={OUTBOUND_DOCS_URL}
            target="_blank"
            rel="noreferrer"
            className="underline decoration-edge underline-offset-2 hover:text-bright"
          >
            what leaves your machines
          </a>
          .
        </span>
      )}
      {actions.length > 0 && (
        <div className="flex justify-end gap-2">
          {actions.map((action) => (
            <IconButton
              key={action}
              title={
                connected
                  ? ACTION_TITLES[action]
                  : "The Outpost must be connected to change the editor tunnel"
              }
              testId={`machine-tunnel-${action}`}
              className="w-auto px-1"
              disabled={!connected}
              onClick={
                {
                  enable: onEnable,
                  restart: onRestart,
                  retry: onEnable,
                  disable: onDisable,
                }[action]
              }
            >
              {action}
            </IconButton>
          ))}
        </div>
      )}
    </>
  );
}
