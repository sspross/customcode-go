import type { MachineStatus } from "@/api/types";

export type TerminalOffer =
  | { kind: "open" }
  | { kind: "applying"; notice: string }
  | { kind: "outdated"; notice: string }
  | { kind: "failed"; notice: string };

type ReportedFitness = Pick<MachineStatus, "fitness" | "outpost">;

export const TERMINAL_OFFERED: TerminalOffer = { kind: "open" };

export function terminalOffer(
  machineName: string,
  machine: ReportedFitness | null,
  statusEntry: ReportedFitness | null | undefined,
): TerminalOffer {
  const reported = statusEntry ?? machine;
  if (!reported) return TERMINAL_OFFERED;
  const { fitness, outpost } = reported;
  if (fitness.verdict === "fit") return TERMINAL_OFFERED;
  if (fitness.verdict === "unfit") {
    return { kind: "failed", notice: fitness.refusal ?? "" };
  }
  if (outpost.state === "outdated") {
    return {
      kind: "outdated",
      notice: `${machineName}'s Outpost is outdated. Its config applies once it is upgraded on the Machine's page.`,
    };
  }
  return { kind: "applying", notice: `${machineName} is applying its config` };
}
