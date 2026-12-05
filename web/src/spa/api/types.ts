import type { components } from "./schema";

export type Me = components["schemas"]["MeOut"];
export type Project = components["schemas"]["ProjectOut"];
export type ProjectDraft = components["schemas"]["ProjectIn"];
export type OpenProjectResult = components["schemas"]["OpenProjectOut"];
export type Terminal = components["schemas"]["TerminalOut"];

export type NotebookItem = components["schemas"]["NotebookItemOut"];

export type Rucksack = components["schemas"]["RucksackOut"];

export type SkillSource = components["schemas"]["SkillSourceOut"];
export type SkillUpdateResult = components["schemas"]["SkillUpdateOut"];
export type ConfigDir = components["schemas"]["ConfigDirOut"];
export type ConfigDirFile = components["schemas"]["ConfigDirFileOut"];
export type ConfigDirOverride = components["schemas"]["ConfigDirOverrideOut"];
export type MachineLocalPaths = components["schemas"]["MachineLocalPathsOut"];
export type EnvItem = components["schemas"]["EnvItemOut"];
export type EnvItemDraft = components["schemas"]["EnvItemIn"];
export type EnvProjectsDraft = components["schemas"]["EnvProjectsIn"];
export type Machine = components["schemas"]["MachineOut"];
export type MachineDraft = components["schemas"]["MachineIn"];

export type MachineEnrollment = components["schemas"]["MachineEnrollmentOut"];

export type MachineStatus = components["schemas"]["MachineStatusOut"];
export type Outpost = components["schemas"]["OutpostOut"];
export type MachineRemoval = components["schemas"]["MachineRemovalOut"];
export type OutpostUpgradePreview = components["schemas"]["OutpostUpgradeOut"];

export type EditorTunnel = components["schemas"]["EditorTunnelOut"];
export type EditorTunnelReport = components["schemas"]["EditorTunnelReportOut"];

export type OsUpdates = components["schemas"]["OsUpdatesOut"];
export type OutpostUpgradeFailure = components["schemas"]["OutpostUpgradeFailureOut"];

export type Tools = components["schemas"]["ToolsOut"];

export type StatusResult = components["schemas"]["StatusOut"];
export type AgentState = components["schemas"]["AgentState"];

export type Telemetry = components["schemas"]["TelemetryOut"];
export type TerminalTelemetry = components["schemas"]["TerminalTelemetryOut"];

export type RepoStatus = components["schemas"]["RepoStatusOut"];
export type RepoGit = components["schemas"]["RepoGitOut"];
export type RepoUncommitted = components["schemas"]["RepoUncommittedOut"];
export type RepoGithub = components["schemas"]["RepoGithubOut"];
export type RepoPr = components["schemas"]["RepoPrOut"];

export type DropStatus = components["schemas"]["DropStatusOut"];

export type ParcelStatus = components["schemas"]["ParcelStatusOut"];

export type SpawnPreview = components["schemas"]["SpawnPreviewOut"];

export type PaneNode = components["schemas"]["PaneNode"];
export type SplitNode = components["schemas"]["SplitNode"];
export type LayoutNode = PaneNode | SplitNode;
