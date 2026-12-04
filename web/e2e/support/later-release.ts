import { execFile } from "node:child_process";
import { cp, mkdir, writeFile } from "node:fs/promises";
import { join, relative, sep } from "node:path";
import { promisify } from "node:util";
import { REPOSITORY_ROOT } from "./server";

export const LATER_VERSION = "later";
export const LATER_MIGRATION = "999912312359_from_a_later_release";

const GO_SOURCES = ["go.mod", "go.sum", "cmd", "internal"];
const BUILD_OUTPUTS = [
  join("internal", "web", "dist"),
  join("internal", "outpostdist", "builds"),
];
const VERSION_VARIABLE = "github.com/sspross/customcode-go/internal/version.Version";

export async function buildLaterRelease(workDirectory: string): Promise<string> {
  const tree = join(workDirectory, "tree");
  await mkdir(tree, { recursive: true });
  for (const name of GO_SOURCES) {
    await cp(join(REPOSITORY_ROOT, name), join(tree, name), {
      recursive: true,
      filter: (source) =>
        !BUILD_OUTPUTS.some(
          (output) =>
            relative(REPOSITORY_ROOT, source) === output ||
            relative(REPOSITORY_ROOT, source).startsWith(output + sep),
        ),
    });
  }
  await writeFile(
    join(tree, "internal", "store", "migrations", `${LATER_MIGRATION}.sql`),
    "CREATE TABLE from_a_later_release (id INTEGER PRIMARY KEY) STRICT;\n",
  );
  const binary = join(workDirectory, "customcode-later");
  await promisify(execFile)(
    "go",
    [
      "build",
      "-ldflags",
      `-X ${VERSION_VARIABLE}=${LATER_VERSION}`,
      "-o",
      binary,
      "./cmd/customcode",
    ],
    { cwd: tree },
  );
  return binary;
}
