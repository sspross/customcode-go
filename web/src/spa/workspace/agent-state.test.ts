import { expect, it } from "vitest";
import type { AgentState } from "@/api/types";
import { agentStateLook, reportedAgentState } from "@/workspace/agent-state";

it("reads a state from the status poll's map by its id", () => {
  const states: Record<string, AgentState> = { "7": "working", "12": "blocked" };

  expect(reportedAgentState(states, 7)).toBe("working");
  expect(reportedAgentState(states, 12)).toBe("blocked");
});

it("reads none for an absent key and before the first poll", () => {
  expect(reportedAgentState({ "7": "working" }, 8)).toBeUndefined();
  expect(reportedAgentState({}, 7)).toBeUndefined();
  expect(reportedAgentState(undefined, 7)).toBeUndefined();
});

it("gives no look to none or to a state this build does not know", () => {
  expect(agentStateLook(undefined)).toBeNull();
  expect(agentStateLook("none" as AgentState)).toBeNull();
  expect(agentStateLook("toString" as AgentState)).toBeNull();
});
