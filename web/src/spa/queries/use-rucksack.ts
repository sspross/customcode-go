import {
  type QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { apiClient } from "@/api/client";
import type { components } from "@/api/schema";
import type {
  EnvItem,
  EnvItemDraft,
  EnvProjectsDraft,
  Rucksack,
  SkillUpdateResult,
} from "@/api/types";
import type { OverrideUnit } from "@/workspace/config-dir-override";
import type { ConfigEntry, ConfigSection } from "@/workspace/config-section";
import { envErrorMessage } from "@/workspace/rucksack-editor";

const rucksackKeys = {
  all: () => ["rucksack"] as const,
  configDirFile: (section: ConfigSection, path: string) =>
    ["rucksack", "config-dir-file", section, path] as const,
  offeredSkills: (ownerRepo: string, ref: string, sourceId: number | null) =>
    ["rucksack", "offered-skills", ownerRepo, ref, sourceId] as const,
};

function forgetCachedFilesAndCached404s(queryClient: QueryClient): void {
  queryClient.removeQueries({ queryKey: ["rucksack", "config-dir-file"] });
}

export function useRucksack() {
  return useQuery<Rucksack>({
    queryKey: rucksackKeys.all(),
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/api/rucksack", {});
      if (error) throw error;
      return data!;
    },
  });
}

export type ConfigDirFileContent = components["schemas"]["ConfigDirFileContentOut"];

export class ConfigDirFileError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.name = "ConfigDirFileError";
    this.status = status;
  }
}

export function useConfigDirFile(entry: ConfigEntry | null) {
  return useQuery<ConfigDirFileContent, ConfigDirFileError>({
    queryKey: rucksackKeys.configDirFile(entry?.section ?? "shared", entry?.path ?? ""),
    enabled: entry != null,
    retry: false,
    queryFn: async () => {
      const { data, response } = await apiClient.GET("/api/rucksack/config-dir/file", {
        params: {
          query: { path: entry?.path ?? "", section: entry?.section ?? "shared" },
        },
      });
      if (data == null) {
        throw new ConfigDirFileError(
          response.status,
          response.status === 404
            ? "That file is not in the Config Dir."
            : `Could not read that file (${response.status}).`,
        );
      }
      return data;
    },
  });
}

function refusalMessage(
  result: unknown,
  status: number,
  fallback = "Could not save that file",
): string {
  const body = (result as { error?: unknown } | null)?.error;
  if (body != null && typeof body === "object" && "detail" in body) {
    const detail = (body as { detail?: unknown }).detail;
    if (typeof detail === "string" && detail !== "") return detail;
  }
  return `${fallback} (${status}).`;
}

export function useSaveConfigDirFile() {
  const queryClient = useQueryClient();
  return useMutation<
    ConfigDirFileContent,
    ConfigDirFileError,
    ConfigEntry & { text: string }
  >({
    mutationKey: ["rucksack", "config-dir-file", "save"],
    mutationFn: async ({ section, path, text }) => {
      const result = await apiClient.PUT("/api/rucksack/config-dir/file", {
        params: { query: { path, section } },
        body: { text },
      });
      if (result.data == null) {
        const status = result.response.status;
        throw new ConfigDirFileError(status, refusalMessage(result, status));
      }
      return result.data;
    },
    onSuccess: (saved) => {
      queryClient.setQueryData(
        rucksackKeys.configDirFile(saved.section, saved.path),
        saved,
      );
      queryClient.invalidateQueries({ queryKey: rucksackKeys.all() });
    },
  });
}

export function useCreateConfigDirFile() {
  const queryClient = useQueryClient();
  return useMutation<
    ConfigDirFileContent,
    ConfigDirFileError,
    ConfigEntry & { text: string }
  >({
    mutationKey: ["rucksack", "config-dir-file", "create"],
    mutationFn: async ({ section, path, text }) => {
      const result = await apiClient.POST("/api/rucksack/config-dir/file", {
        body: { path, section, text },
      });
      if (result.data == null) {
        const status = result.response.status;
        throw new ConfigDirFileError(
          status,
          refusalMessage(result, status, "Could not create that file"),
        );
      }
      return result.data;
    },
    onSuccess: (created) => {
      queryClient.setQueryData(
        rucksackKeys.configDirFile(created.section, created.path),
        created,
      );
      queryClient.invalidateQueries({ queryKey: rucksackKeys.all() });
    },
  });
}

export interface OverrideRequest {
  section: ConfigSection;
  path: string;
  unit: OverrideUnit;
}

export function useOverrideForHarness() {
  const queryClient = useQueryClient();
  return useMutation<ConfigEntry, ConfigDirFileError, OverrideRequest>({
    mutationKey: ["rucksack", "config-dir-file", "override"],
    mutationFn: async ({ section, path, unit }) => {
      const result = await apiClient.POST("/api/rucksack/config-dir/override", {
        body: { path, section, unit },
      });
      if (result.data == null) {
        const status = result.response.status;
        throw new ConfigDirFileError(
          status,
          refusalMessage(result, status, "Could not create that override"),
        );
      }
      return result.data;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: rucksackKeys.all() });
      forgetCachedFilesAndCached404s(queryClient);
    },
  });
}

export function useDeleteConfigDirEntry() {
  const queryClient = useQueryClient();
  return useMutation<void, ConfigDirFileError, ConfigEntry & { kind: "file" | "dir" }>({
    mutationKey: ["rucksack", "config-dir-file", "delete"],
    mutationFn: async ({ section, path, kind }) => {
      const result = await apiClient.DELETE(
        kind === "dir"
          ? "/api/rucksack/config-dir/directory"
          : "/api/rucksack/config-dir/file",
        { params: { query: { path, section } } },
      );
      if (result.response.status !== 204) {
        const status = result.response.status;
        throw new ConfigDirFileError(
          status,
          refusalMessage(result, status, "Could not delete that"),
        );
      }
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: rucksackKeys.all() });
      forgetCachedFilesAndCached404s(queryClient);
    },
  });
}

export type SkillOffer = components["schemas"]["SkillOfferOut"];
export type OfferedSkill = components["schemas"]["OfferedSkillOut"];
export type SkillImportDraft = components["schemas"]["SkillImportIn"];
export type SkillUpdateDraft = components["schemas"]["SkillUpdateIn"];

export interface SkillOfferTarget {
  ownerRepo: string;
  ref: string;
  sourceId?: number;
}

export function useOfferedSkills(target: SkillOfferTarget | null) {
  return useQuery<SkillOffer, Error>({
    queryKey: rucksackKeys.offeredSkills(
      target?.ownerRepo ?? "",
      target?.ref ?? "",
      target?.sourceId ?? null,
    ),
    enabled: target != null,
    retry: false,
    staleTime: 5 * 60 * 1000,
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET(
        "/api/rucksack/skill-sources/offered",
        {
          params: {
            query: {
              owner_repo: target?.ownerRepo ?? "",
              ref: target?.ref,
              for_source_id: target?.sourceId,
            },
          },
        },
      );
      if (data == null) {
        throw new Error(
          envErrorMessage(error, `Could not read that repo (${response.status}).`),
        );
      }
      return data;
    },
  });
}

export function useImportSkills() {
  const queryClient = useQueryClient();
  return useMutation<Rucksack, Error, SkillImportDraft>({
    mutationKey: ["rucksack", "skills", "import"],
    mutationFn: async (payload) => {
      const { data, error, response } = await apiClient.POST(
        "/api/rucksack/skill-sources",
        { body: payload },
      );
      if (data == null) {
        throw new Error(
          envErrorMessage(error, `Could not import those skills (${response.status}).`),
        );
      }
      return data;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: rucksackKeys.all() }),
  });
}

export function useUpdateSkillSource() {
  const queryClient = useQueryClient();
  return useMutation<
    SkillUpdateResult,
    Error,
    { sourceId: number; draft: SkillUpdateDraft }
  >({
    mutationKey: ["rucksack", "skill-source", "update"],
    mutationFn: async ({ sourceId, draft }) => {
      const { data, error, response } = await apiClient.POST(
        "/api/rucksack/skill-sources/{source_id}/update",
        { params: { path: { source_id: sourceId } }, body: draft },
      );
      if (data == null) {
        throw new Error(
          envErrorMessage(error, `Could not update that source (${response.status}).`),
        );
      }
      return data;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: rucksackKeys.all() });
      forgetCachedFilesAndCached404s(queryClient);
    },
  });
}

export function useRemoveSkillSource() {
  const queryClient = useQueryClient();
  return useMutation<void, Error, number>({
    mutationKey: ["rucksack", "skill-source", "remove"],
    mutationFn: async (sourceId) => {
      const result = await apiClient.DELETE("/api/rucksack/skill-sources/{source_id}", {
        params: { path: { source_id: sourceId } },
      });
      if (result.response.status !== 204) {
        const status = result.response.status;
        throw new Error(refusalMessage(result, status, "Could not remove that source"));
      }
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: rucksackKeys.all() });
      forgetCachedFilesAndCached404s(queryClient);
    },
  });
}

export function useCreateEnvVariable() {
  const queryClient = useQueryClient();
  return useMutation<Rucksack, unknown, EnvItemDraft>({
    mutationKey: ["rucksack", "env", "create"],
    mutationFn: async (draft) => {
      const { data, error } = await apiClient.POST("/api/rucksack/env", {
        body: draft,
      });
      if (error) throw error;
      return data!;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: rucksackKeys.all() }),
  });
}

export function useSetEnvVariableProjects() {
  const queryClient = useQueryClient();
  return useMutation<
    EnvItem,
    unknown,
    { envId: number; reach: EnvProjectsDraft },
    { previous?: Rucksack }
  >({
    mutationKey: ["rucksack", "env", "projects"],
    mutationFn: async ({ envId, reach }) => {
      const { data, error } = await apiClient.PUT("/api/env/{env_id}/projects", {
        params: { path: { env_id: envId } },
        body: reach,
      });
      if (error) throw error;
      return data!;
    },
    onMutate: async ({ envId, reach }) => {
      await queryClient.cancelQueries({ queryKey: rucksackKeys.all() });
      const previous = queryClient.getQueryData<Rucksack>(rucksackKeys.all());
      queryClient.setQueryData<Rucksack>(rucksackKeys.all(), (old) =>
        old == null
          ? old
          : {
              ...old,
              env: old.env.map((variable) =>
                variable.id === envId
                  ? { ...variable, project_ids: reach.project_ids ?? [] }
                  : variable,
              ),
            },
      );
      return { previous };
    },
    onError: (_error, _variables, context) => {
      if (context?.previous) {
        queryClient.setQueryData(rucksackKeys.all(), context.previous);
      }
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: rucksackKeys.all() }),
  });
}

export function useUpdateEnvItem() {
  const queryClient = useQueryClient();
  return useMutation<unknown, unknown, { id: number; draft: EnvItemDraft }>({
    mutationKey: ["rucksack", "env", "update"],
    mutationFn: async ({ id, draft }) => {
      const { data, error } = await apiClient.PUT("/api/env/{env_id}", {
        params: { path: { env_id: id } },
        body: draft,
      });
      if (error) throw error;
      return data;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: rucksackKeys.all() }),
  });
}

export function useDeleteEnvItem() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, number>({
    mutationKey: ["rucksack", "env", "delete"],
    mutationFn: async (envId) => {
      const { error } = await apiClient.DELETE("/api/env/{env_id}", {
        params: { path: { env_id: envId } },
      });
      if (error) throw error;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: rucksackKeys.all() }),
  });
}
