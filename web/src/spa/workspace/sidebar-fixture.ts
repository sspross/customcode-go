import type { Machine, Project } from "@/api/types";

export function machine(id: number, name: string): Machine {
  return {
    id,
    name,
    hostname: `${name}.local`,
    color: "",
    enrolled: true,
    connected: true,
    rtt_ms: null,
    outpost: {
      state: "unknown",
      version: "",
      os: "",
      arch: "",
      hash: "",
      offered_hash: "",
      reenroll_needed: false,
    },
    tools: null,
    fitness: { verdict: "fit", refusal: null },
    last_seen_at: null,
    projects_count: 0,
  };
}

export function project(
  id: number,
  name: string,
  machineId: number | null,
  pinned = false,
): Project {
  return {
    id,
    name,
    machine_id: machineId,
    machine_name: null,
    remote_dir: `~/${name}`,
    enrollment_hint: "",
    color: "",
    pinned,
  };
}
