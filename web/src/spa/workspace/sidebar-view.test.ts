import { expect, it } from "vitest";
import type { Machine, Project } from "@/api/types";
import { machine, project } from "@/workspace/sidebar-fixture";
import { groupProjectsByMachine } from "@/workspace/sidebar-view";

function shape(machines: Machine[], projects: Project[]) {
  const { groups, noMachine } = groupProjectsByMachine(machines, projects);
  return {
    groups: groups.map((group) => [
      group.machine.name,
      group.projects.map((p) => p.name),
    ]),
    noMachine: noMachine.map((p) => p.name),
  };
}

it("sorts Machines by name, then id", () => {
  const result = shape(
    [machine(3, "zeta"), machine(2, "alpha"), machine(1, "alpha")],
    [],
  );

  expect(result.groups.map(([name]) => name)).toEqual(["alpha", "alpha", "zeta"]);
  const { groups } = groupProjectsByMachine(
    [machine(3, "zeta"), machine(2, "alpha"), machine(1, "alpha")],
    [],
  );
  expect(groups.map((group) => group.machine.id)).toEqual([1, 2, 3]);
});

it("puts pinned Projects first inside a group, then sorts by name", () => {
  const result = shape(
    [machine(1, "alpha")],
    [
      project(1, "web", 1),
      project(2, "api", 1),
      project(3, "infra", 1, true),
      project(4, "docs", 1, true),
    ],
  );

  expect(result.groups).toEqual([["alpha", ["docs", "infra", "api", "web"]]]);
});

it("gives a Machine with no Projects an empty group", () => {
  const result = shape(
    [machine(1, "alpha"), machine(2, "beta")],
    [project(1, "web", 2)],
  );

  expect(result.groups).toEqual([
    ["alpha", []],
    ["beta", ["web"]],
  ]);
});

it("puts Projects without a Machine and Projects naming an unknown Machine in No Machine", () => {
  const result = shape(
    [machine(1, "alpha")],
    [project(1, "web", 1), project(2, "orphan", null), project(3, "raced", 99)],
  );

  expect(result.groups).toEqual([["alpha", ["web"]]]);
  expect(result.noMachine).toEqual(["orphan", "raced"]);
});

it("puts every Project in No Machine when there are no Machines", () => {
  const result = shape([], [project(1, "web", 1), project(2, "api", null)]);

  expect(result.groups).toEqual([]);
  expect(result.noMachine).toEqual(["api", "web"]);
});

it("sorts out-of-order input the way the server orders it", () => {
  const result = shape(
    [machine(2, "beta"), machine(1, "alpha")],
    [
      project(5, "zed", 2),
      project(4, "app", 2, true),
      project(3, "same", 1),
      project(2, "same", 1),
      project(1, "lone", null, true),
      project(6, "aaa", null),
    ],
  );

  expect(result.groups).toEqual([
    ["alpha", ["same", "same"]],
    ["beta", ["app", "zed"]],
  ]);
  expect(result.noMachine).toEqual(["lone", "aaa"]);
  const { groups } = groupProjectsByMachine(
    [machine(2, "beta"), machine(1, "alpha")],
    [project(3, "same", 1), project(2, "same", 1)],
  );
  expect(groups[0].projects.map((p) => p.id)).toEqual([2, 3]);
});
