import { Fragment } from "react";
import { cn } from "@/lib/utils";
import { GitBranchIcon } from "@/workspace/icons";
import { InlineContextBar } from "@/workspace/meter";
import {
  type MiniDescriptor,
  type MiniStripInputs,
  miniStrip,
} from "@/workspace/mini-strip-logic";
import { ModelBadge } from "@/workspace/model-badge";

type GitMini = Extract<MiniDescriptor, { kind: "git" }>;
type GithubMini = Extract<MiniDescriptor, { kind: "github" }>;
type ClaudeMini = Extract<MiniDescriptor, { kind: "claude" }>;

export function MiniStrip(props: MiniStripInputs) {
  const minis: MiniDescriptor[] = miniStrip(props);
  if (minis.length === 0) return null;

  return (
    <div
      data-testid="mini-strip"
      className="flex flex-none items-center gap-3 border-t border-border bg-panel px-3 py-1 text-[11px] text-faint"
    >
      {minis.map((mini, index) => (
        <Fragment key={mini.kind}>
          {index > 0 && (
            <span
              data-testid="mini-divider"
              aria-hidden="true"
              className="w-px flex-none self-stretch bg-border"
            />
          )}
          <Mini mini={mini} />
        </Fragment>
      ))}
    </div>
  );
}

function Mini({ mini }: { mini: MiniDescriptor }) {
  switch (mini.kind) {
    case "git":
      return <GitMiniView mini={mini} />;
    case "github":
      return <GithubMiniView mini={mini} />;
    case "claude":
      return <ClaudeMiniView mini={mini} />;
  }
}

function GitMiniView({ mini }: { mini: GitMini }) {
  return (
    <span
      data-testid="mini-git"
      className="flex min-w-0 shrink items-center gap-1.5 text-mid"
    >
      <GitBranchIcon className="flex-none text-faint" />
      <span className="min-w-0 truncate" title={mini.branch}>
        {mini.branch}
      </span>
    </span>
  );
}

function GithubMiniView({ mini }: { mini: GithubMini }) {
  const checks = mini.checks;
  return (
    <span
      data-testid="mini-github"
      className="flex flex-none items-center gap-1.5 tabular-nums text-mid"
    >
      <span>#{mini.prNumber}</span>
      {checks && (
        <span
          role="img"
          aria-label={checks.word}
          title={checks.word}
          className={cn("flex-none leading-none", checksColor(checks.tone))}
        >
          {checks.glyph}
        </span>
      )}
    </span>
  );
}

function ClaudeMiniView({ mini }: { mini: ClaudeMini }) {
  const context = mini.context;
  return (
    <span
      data-testid="mini-claude"
      className="flex min-w-0 flex-auto items-center gap-2"
    >
      {mini.model != null && (
        <ModelBadge model={mini.model} className="min-w-0 shrink" />
      )}
      {mini.effort != null && (
        <span data-testid="mini-effort" className="flex-none text-dim">
          {mini.effort}
        </span>
      )}
      {context != null && (
        <span className="flex-1">
          <InlineContextBar
            usedTokens={context.usedTokens}
            usedPercentage={context.usedPercentage}
            windowTokens={context.windowTokens}
          />
        </span>
      )}
    </span>
  );
}

function checksColor(tone: "ok" | "attention" | "dim"): string {
  return tone === "ok"
    ? "text-ok"
    : tone === "attention"
      ? "text-attention"
      : "text-dim";
}
