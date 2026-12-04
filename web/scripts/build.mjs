import { spawnSync } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  renameSync,
  rmSync,
} from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const webDirectory = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const publishedBundle = resolve(webDirectory, "../internal/web/dist");
const workDirectory = join(webDirectory, "node_modules/.cache/customcode-web-build");
const publishAttempts = 20;

function filesOf(directory, prefix = "") {
  return readdirSync(directory, { withFileTypes: true })
    .flatMap((entry) =>
      entry.isDirectory()
        ? filesOf(join(directory, entry.name), `${prefix}${entry.name}/`)
        : [`${prefix}${entry.name}`],
    )
    .sort();
}

function holdTheSameFiles(oneDirectory, otherDirectory) {
  if (!existsSync(oneDirectory) || !existsSync(otherDirectory)) {
    return false;
  }
  try {
    const names = filesOf(oneDirectory);
    return (
      names.join("\n") === filesOf(otherDirectory).join("\n") &&
      names.every((name) =>
        readFileSync(join(oneDirectory, name)).equals(
          readFileSync(join(otherDirectory, name)),
        ),
      )
    );
  } catch (error) {
    if (error.code === "ENOENT") {
      return false;
    }
    throw error;
  }
}

function moveUnlessTheTargetIsThere(from, to) {
  try {
    renameSync(from, to);
    return true;
  } catch (error) {
    if (["ENOENT", "ENOTEMPTY", "EEXIST"].includes(error.code)) {
      return false;
    }
    throw error;
  }
}

function publishUnlessUnchanged(freshBundle, retiredDirectory) {
  for (let attempt = 0; attempt < publishAttempts; attempt += 1) {
    if (holdTheSameFiles(publishedBundle, freshBundle)) {
      return;
    }
    moveUnlessTheTargetIsThere(publishedBundle, join(retiredDirectory, `${attempt}`));
    if (moveUnlessTheTargetIsThere(freshBundle, publishedBundle)) {
      return;
    }
  }
  throw new Error(`other builds kept replacing ${publishedBundle}`);
}

mkdirSync(workDirectory, { recursive: true });
const buildDirectory = mkdtempSync(join(workDirectory, "build-"));
let exitCode = 0;
try {
  const freshBundle = join(buildDirectory, "dist");
  const retiredDirectory = join(buildDirectory, "retired");
  mkdirSync(retiredDirectory);
  const built = spawnSync(
    "vite",
    ["build", "--bypass-lock", "--outDir", freshBundle, "--emptyOutDir"],
    { cwd: webDirectory, stdio: "inherit", shell: process.platform === "win32" },
  );
  if (built.status === 0) {
    publishUnlessUnchanged(freshBundle, retiredDirectory);
  } else {
    exitCode = built.status ?? 1;
  }
} finally {
  rmSync(buildDirectory, { recursive: true, force: true });
}
process.exit(exitCode);
