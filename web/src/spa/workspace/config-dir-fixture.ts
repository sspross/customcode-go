import type { ConfigDirFile } from "@/api/types";
import { SHARED_SECTION } from "@/workspace/config-section";

export function configDirFile(
  path: string,
  overrides: Partial<ConfigDirFile> = {},
): ConfigDirFile {
  return {
    path,
    section: SHARED_SECTION,
    size_bytes: 100,
    read_only: false,
    read_only_reason: null,
    deploy_owned: false,
    override: { kind: "available", unit: "file", path, reason: null },
    ...overrides,
  };
}
