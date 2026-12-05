import { describe, expect, it } from "vitest";
import type { Telemetry } from "@/api/types";
import { reportedTelemetry } from "./reported-telemetry";

function report(model: string): Telemetry {
  return {
    model,
    effort: null,
    context: null,
    rate_limits: null,
    last_seen_at: "2026-11-18T08:00:00Z",
  };
}

describe("reportedTelemetry", () => {
  it("names Claude Code as the reporter of a Claude Code Terminal", () => {
    const telemetry = report("claude-opus-4-8");
    expect(reportedTelemetry({ claude: telemetry, antigravity: null })).toEqual({
      agent: "claude",
      telemetry,
    });
  });

  it("names Antigravity as the reporter of an Antigravity Terminal", () => {
    const telemetry = report("Gemini 4 Argon (Medium)");
    expect(reportedTelemetry({ claude: null, antigravity: telemetry })).toEqual({
      agent: "antigravity",
      telemetry,
    });
  });

  it("is silent for a Terminal that has reported nothing", () => {
    expect(reportedTelemetry(null)).toBeNull();
    expect(reportedTelemetry(undefined)).toBeNull();
    expect(reportedTelemetry({})).toBeNull();
  });
});
