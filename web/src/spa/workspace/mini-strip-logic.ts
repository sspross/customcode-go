import type { RepoStatus, Telemetry } from "@/api/types";
import {
  type ChecksIndicator,
  checksIndicator,
  githubBlock,
  headerBranch,
} from "@/workspace/github-section";
import { type ContextReading, contextReading } from "@/workspace/meter-logic";

export interface MiniStripInputs {
  projectSelected: boolean;
  repoStatus: RepoStatus | null;
  telemetry: Telemetry | null;
}

export type MiniDescriptor =
  | { kind: "git"; branch: string }
  | { kind: "github"; prNumber: number; checks: ChecksIndicator | null }
  | {
      kind: "claude";
      model: string | null;
      effort: string | null;
      context: ContextReading | null;
    };

export function miniStrip(inputs: MiniStripInputs): MiniDescriptor[] {
  if (!inputs.projectSelected) return [];

  const minis: MiniDescriptor[] = [];

  const branch: string | null = headerBranch(inputs.repoStatus ?? undefined);
  if (branch != null) minis.push({ kind: "git", branch });

  const status: RepoStatus | null = inputs.repoStatus;
  const pr =
    status?.state === "ok" && githubBlock(status.github).kind === "ok"
      ? (status.github?.pr ?? null)
      : null;
  if (pr != null) {
    minis.push({
      kind: "github",
      prNumber: pr.number,
      checks: checksIndicator(pr.checks),
    });
  }

  const telemetry: Telemetry | null = inputs.telemetry;
  if (telemetry != null) {
    const model: string | null = telemetry.model ?? null;
    const context: ContextReading | null = contextReading(
      telemetry.model,
      telemetry.context,
    );
    if (model != null || context != null)
      minis.push({ kind: "claude", model, effort: telemetry.effort ?? null, context });
  }

  return minis;
}
