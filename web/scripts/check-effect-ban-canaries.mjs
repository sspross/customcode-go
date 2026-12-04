import { execFileSync } from "node:child_process";
import {
  copyFileSync,
  cpSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const EFFECT_RULE = "lint/style/noRestrictedImports";
const TIMER_RULE = "lint/style/noRestrictedGlobals";
const BIOME_BAN_RULES = [EFFECT_RULE, TIMER_RULE];

const EFFECT_IMPORT = 'import { useEffect } from "react";\nuseEffect(() => {});\n';
const LAYOUT_EFFECT_IMPORT =
  'import { useLayoutEffect } from "react";\nuseLayoutEffect(() => {});\n';
const RENAMED_EFFECT_IMPORT =
  'import { useEffect as onCommit } from "react";\nonCommit(() => {});\n';
const STATE_IMPORT = 'import { useState } from "react";\nexport const use = useState;\n';
const TIMEOUT_CALL = "export const timer = setTimeout(() => {}, 1);\n";
const INTERVAL_CALL = "export const timer = setInterval(() => {}, 1);\n";
const FRAME_CALL = "export const frame = requestAnimationFrame(() => {});\n";
const TIMER_TYPE = "export let timer: ReturnType<typeof setTimeout> | undefined;\n";
const CLEAR_CALL = "export const stop = (timer: number) => clearTimeout(timer);\n";

const REACT_NAMESPACE = 'import * as React from "react";\n';
const EFFECT_MEMBER = `${REACT_NAMESPACE}React.useEffect(() => {});\n`;
const EFFECT_DESTRUCTURED = `${REACT_NAMESPACE}const { useEffect } = React;\nuseEffect(() => {});\n`;
const EFFECT_DESTRUCTURED_RENAMED = `${REACT_NAMESPACE}const { useEffect: onCommit } = React;\nonCommit(() => {});\n`;
const LAYOUT_EFFECT_DESTRUCTURED = `${REACT_NAMESPACE}const { useLayoutEffect } = React;\nuseLayoutEffect(() => {});\n`;
const EFFECT_BRACKET = `${REACT_NAMESPACE}React["useEffect"](() => {});\n`;
const STATE_DESTRUCTURED = `${REACT_NAMESPACE}const { useState } = React;\nexport const use = useState;\n`;
const TIMEOUT_MEMBER = "export const timer = window.setTimeout(() => {}, 1);\n";
const TIMEOUT_DESTRUCTURED =
  "const { setTimeout: schedule } = window;\nexport const timer = schedule(() => {}, 1);\n";
const INTERVAL_DESTRUCTURED =
  "const { setInterval: every } = globalThis;\nexport const timer = every(() => {}, 1);\n";
const TIMEOUT_BRACKET = 'export const timer = window["setTimeout"](() => {}, 1);\n';
const CLEAR_DESTRUCTURED =
  "const { clearTimeout: stop } = window;\nexport const clear = (timer: number) => stop(timer);\n";

const suppressed = (category, code) =>
  `// biome-ignore ${category}: a canary, not a reason\n${code}`;
const SUPPRESSED_EFFECT_IMPORT = suppressed("lint/style/noRestrictedImports", EFFECT_IMPORT);
const GROUP_SUPPRESSED_EFFECT_IMPORT = suppressed("lint/style", EFFECT_IMPORT);
const LINT_SUPPRESSED_EFFECT_IMPORT = suppressed("lint", EFFECT_IMPORT);
const SUPPRESSED_TIMEOUT_CALL = suppressed("lint/style/noRestrictedGlobals", TIMEOUT_CALL);
const SUPPRESSED_DIRECTION = suppressed(
  "lint/style/noRestrictedImports",
  'import "@/workspace/layout";\n',
);
const SUPPRESSED_REGEX = suppressed(
  "lint/suspicious/noControlCharactersInRegex",
  "export const pattern = /\\u001b/;\n",
);

const EFFECT_ACCESS_TS = "no-effect-access-ts";
const EFFECT_ACCESS_TSX = "no-effect-access-tsx";
const TIMER_ACCESS_TS = "no-timer-access-ts";
const TIMER_ACCESS_TSX = "no-timer-access-tsx";
const EFFECT_SUPPRESSION_TS = "no-effect-ban-suppression-ts";
const EFFECT_SUPPRESSION_TSX = "no-effect-ban-suppression-tsx";
const TIMER_SUPPRESSION_TS = "no-timer-ban-suppression-ts";
const TIMER_SUPPRESSION_TSX = "no-timer-ban-suppression-tsx";
const AST_GREP_BAN_RULE = /^no-(effect|timer)-/;
const REPORT_BUFFER_BYTES = 64 * 1024 * 1024;

const CANARIES = [
  { path: "src/spa/workspace/effect.tsx", code: EFFECT_IMPORT, fires: EFFECT_RULE },
  {
    path: "src/spa/workspace/layout-effect.tsx",
    code: LAYOUT_EFFECT_IMPORT,
    fires: EFFECT_RULE,
  },
  {
    path: "src/spa/workspace/renamed-effect.tsx",
    code: RENAMED_EFFECT_IMPORT,
    fires: EFFECT_RULE,
  },
  { path: "src/spa/App.tsx", code: EFFECT_IMPORT, fires: EFFECT_RULE },
  { path: "src/main.tsx", code: EFFECT_IMPORT, fires: EFFECT_RULE },
  { path: "src/spa/components/effect.tsx", code: EFFECT_IMPORT, fires: EFFECT_RULE },
  { path: "src/spa/components/ui/effect.tsx", code: EFFECT_IMPORT, fires: EFFECT_RULE },
  { path: "src/spa/queries/effect.ts", code: EFFECT_IMPORT, fires: EFFECT_RULE },
  { path: "src/spa/api/effect.ts", code: EFFECT_IMPORT, fires: EFFECT_RULE },
  { path: "src/spa/lib/effect.ts", code: EFFECT_IMPORT, fires: EFFECT_RULE },
  { path: "src/spa/workspace/effect.test.tsx", code: EFFECT_IMPORT, fires: EFFECT_RULE },
  { path: "src/spa/workspace/state.tsx", code: STATE_IMPORT, fires: null },
  { path: "src/spa/hooks/effect.ts", code: EFFECT_IMPORT, fires: null },
  { path: "src/spa/hooks/layout-effect.ts", code: LAYOUT_EFFECT_IMPORT, fires: null },

  { path: "src/spa/workspace/timeout.ts", code: TIMEOUT_CALL, fires: TIMER_RULE },
  { path: "src/spa/workspace/interval.ts", code: INTERVAL_CALL, fires: TIMER_RULE },
  { path: "src/spa/workspace/frame.ts", code: FRAME_CALL, fires: TIMER_RULE },
  { path: "src/spa/workspace/timer-type.ts", code: TIMER_TYPE, fires: TIMER_RULE },
  { path: "src/main.ts", code: TIMEOUT_CALL, fires: TIMER_RULE },
  { path: "src/spa/components/ui/timeout.ts", code: TIMEOUT_CALL, fires: TIMER_RULE },
  { path: "src/spa/queries/timeout.ts", code: TIMEOUT_CALL, fires: TIMER_RULE },
  { path: "src/spa/api/timeout.ts", code: TIMEOUT_CALL, fires: TIMER_RULE },
  { path: "src/spa/lib/timeout.ts", code: TIMEOUT_CALL, fires: TIMER_RULE },
  { path: "src/spa/workspace/clear.ts", code: CLEAR_CALL, fires: null },
  { path: "src/spa/hooks/timeout.ts", code: TIMEOUT_CALL, fires: null },
  { path: "src/spa/hooks/interval.ts", code: INTERVAL_CALL, fires: null },
  { path: "src/spa/hooks/frame.ts", code: FRAME_CALL, fires: null },
  { path: "src/spa/workspace/timeout.test.ts", code: TIMEOUT_CALL, fires: null },
  { path: "src/spa/workspace/timeout.test.tsx", code: TIMEOUT_CALL, fires: null },
  { path: "src/spa/queries/interval.test.ts", code: INTERVAL_CALL, fires: null },

  { path: "src/spa/workspace/member.ts", code: EFFECT_MEMBER, astGrep: EFFECT_ACCESS_TS },
  {
    path: "src/spa/workspace/destructured.ts",
    code: EFFECT_DESTRUCTURED,
    astGrep: EFFECT_ACCESS_TS,
  },
  {
    path: "src/spa/workspace/destructured.tsx",
    code: EFFECT_DESTRUCTURED,
    astGrep: EFFECT_ACCESS_TSX,
  },
  {
    path: "src/spa/components/ui/renamed.tsx",
    code: EFFECT_DESTRUCTURED_RENAMED,
    astGrep: EFFECT_ACCESS_TSX,
  },
  {
    path: "src/spa/queries/layout.ts",
    code: LAYOUT_EFFECT_DESTRUCTURED,
    astGrep: EFFECT_ACCESS_TS,
  },
  { path: "src/spa/lib/bracket.ts", code: EFFECT_BRACKET, astGrep: EFFECT_ACCESS_TS },
  { path: "src/main-bracket.tsx", code: EFFECT_BRACKET, astGrep: EFFECT_ACCESS_TSX },
  {
    path: "src/spa/workspace/destructured.test.tsx",
    code: EFFECT_DESTRUCTURED,
    astGrep: EFFECT_ACCESS_TSX,
  },
  { path: "src/spa/workspace/destructured-state.ts", code: STATE_DESTRUCTURED },
  { path: "src/spa/hooks/member.ts", code: EFFECT_MEMBER },
  { path: "src/spa/hooks/destructured.ts", code: EFFECT_DESTRUCTURED },
  { path: "src/spa/hooks/bracket.tsx", code: EFFECT_BRACKET },

  {
    path: "src/spa/workspace/window-timeout.ts",
    code: TIMEOUT_MEMBER,
    astGrep: TIMER_ACCESS_TS,
  },
  {
    path: "src/spa/workspace/destructured-timeout.ts",
    code: TIMEOUT_DESTRUCTURED,
    astGrep: TIMER_ACCESS_TS,
  },
  {
    path: "src/spa/components/ui/destructured-timeout.tsx",
    code: TIMEOUT_DESTRUCTURED,
    astGrep: TIMER_ACCESS_TSX,
  },
  {
    path: "src/spa/queries/destructured-interval.ts",
    code: INTERVAL_DESTRUCTURED,
    astGrep: TIMER_ACCESS_TS,
  },
  { path: "src/spa/lib/bracket-timeout.ts", code: TIMEOUT_BRACKET, astGrep: TIMER_ACCESS_TS },
  { path: "src/bracket-timeout.tsx", code: TIMEOUT_BRACKET, astGrep: TIMER_ACCESS_TSX },
  { path: "src/spa/workspace/destructured-clear.ts", code: CLEAR_DESTRUCTURED },
  { path: "src/spa/hooks/window-timeout.ts", code: TIMEOUT_MEMBER },
  { path: "src/spa/hooks/destructured-timeout.ts", code: TIMEOUT_DESTRUCTURED },
  { path: "src/spa/hooks/bracket-timeout.ts", code: TIMEOUT_BRACKET },
  { path: "src/spa/workspace/window-timeout.test.ts", code: TIMEOUT_MEMBER },
  { path: "src/spa/workspace/destructured-timeout.test.tsx", code: TIMEOUT_DESTRUCTURED },
  { path: "src/spa/queries/bracket-timeout.test.ts", code: TIMEOUT_BRACKET },

  {
    path: "src/spa/workspace/suppressed-effect.ts",
    code: SUPPRESSED_EFFECT_IMPORT,
    astGrep: EFFECT_SUPPRESSION_TS,
  },
  {
    path: "src/spa/components/ui/suppressed-effect.tsx",
    code: SUPPRESSED_EFFECT_IMPORT,
    astGrep: EFFECT_SUPPRESSION_TSX,
  },
  {
    path: "src/spa/queries/group-suppressed-effect.ts",
    code: GROUP_SUPPRESSED_EFFECT_IMPORT,
    astGrep: EFFECT_SUPPRESSION_TS,
  },
  {
    path: "src/spa/lib/lint-suppressed-effect.ts",
    code: LINT_SUPPRESSED_EFFECT_IMPORT,
    astGrep: EFFECT_SUPPRESSION_TS,
  },
  {
    path: "src/spa/workspace/suppressed-effect.test.tsx",
    code: SUPPRESSED_EFFECT_IMPORT,
    astGrep: EFFECT_SUPPRESSION_TSX,
  },
  {
    path: "src/spa/workspace/suppressed-timeout.ts",
    code: SUPPRESSED_TIMEOUT_CALL,
    astGrep: TIMER_SUPPRESSION_TS,
  },
  {
    path: "src/spa/components/ui/suppressed-timeout.tsx",
    code: SUPPRESSED_TIMEOUT_CALL,
    astGrep: TIMER_SUPPRESSION_TSX,
  },
  {
    path: "src/spa/queries/suppressed-timeout.ts",
    code: SUPPRESSED_TIMEOUT_CALL,
    astGrep: TIMER_SUPPRESSION_TS,
  },
  { path: "src/spa/workspace/suppressed-regex.ts", code: SUPPRESSED_REGEX },
  { path: "src/spa/hooks/suppressed-direction.ts", code: SUPPRESSED_DIRECTION },
  { path: "src/spa/workspace/suppressed-timeout.test.ts", code: SUPPRESSED_TIMEOUT_CALL },
  { path: "src/spa/queries/suppressed-timeout.test.tsx", code: SUPPRESSED_TIMEOUT_CALL },
];

const frontendDir = join(dirname(fileURLToPath(import.meta.url)), "..");
const repoDir = join(frontendDir, "..");
const biomeBin = join(frontendDir, "node_modules", ".bin", "biome");
const FRONTEND_PATH = "web";
const astGrepBin = join(frontendDir, "node_modules", ".bin", "ast-grep");

function stdoutOf(command, args, cwd) {
  try {
    return execFileSync(command, args, {
      cwd,
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
      maxBuffer: REPORT_BUFFER_BYTES,
    });
  } catch (error) {
    if (typeof error.stdout !== "string" || error.stdout === "") throw error;
    return error.stdout;
  }
}

function collect(fired, path, rule) {
  const key = String(path).replaceAll("\\", "/");
  fired.set(key, [...(fired.get(key) ?? []), rule]);
}

function biomeRulesByPath(checkoutDir) {
  const report = stdoutOf(
    biomeBin,
    ["lint", "--reporter=json", "src"],
    join(checkoutDir, FRONTEND_PATH),
  );
  const fired = new Map();
  for (const diagnostic of JSON.parse(report).diagnostics) {
    if (!BIOME_BAN_RULES.includes(diagnostic.category)) continue;
    collect(fired, diagnostic.location.path, diagnostic.category);
  }
  return fired;
}

function astGrepRulesByPath(checkoutDir) {
  const report = stdoutOf(
    astGrepBin,
    ["scan", "--json=compact"],
    checkoutDir,
  );
  const fired = new Map();
  for (const match of JSON.parse(report)) {
    if (!AST_GREP_BAN_RULE.test(match.ruleId)) continue;
    collect(
      fired,
      relative(join(checkoutDir, FRONTEND_PATH), resolve(checkoutDir, match.file)),
      match.ruleId,
    );
  }
  return fired;
}

function mismatch(linter, expected, rules) {
  const unexpected = rules.filter((rule) => !expected.includes(rule));
  const missing = expected.filter((rule) => !rules.includes(rule));
  if (unexpected.length === 0 && missing.length === 0) return null;
  return `${linter} expected ${expected.join(", ") || "no diagnostic"}, got ${
    rules.join(", ") || "no diagnostic"
  }`;
}

const checkoutDir = mkdtempSync(join(tmpdir(), "effect-ban-canaries-"));
const failures = [];
try {
  const canaryFrontendDir = join(checkoutDir, FRONTEND_PATH);
  mkdirSync(canaryFrontendDir, { recursive: true });
  copyFileSync(join(frontendDir, "biome.json"), join(canaryFrontendDir, "biome.json"));
  copyFileSync(join(repoDir, "sgconfig.yml"), join(checkoutDir, "sgconfig.yml"));
  cpSync(join(repoDir, "ast-grep", "rules"), join(checkoutDir, "ast-grep", "rules"), {
    recursive: true,
  });
  for (const canary of CANARIES) {
    const target = join(canaryFrontendDir, canary.path);
    mkdirSync(dirname(target), { recursive: true });
    writeFileSync(target, canary.code);
  }
  const biomeFired = biomeRulesByPath(checkoutDir);
  const astGrepFired = astGrepRulesByPath(checkoutDir);
  for (const canary of CANARIES) {
    const mismatches = [
      mismatch("biome", canary.fires ? [canary.fires] : [], biomeFired.get(canary.path) ?? []),
      mismatch(
        "ast-grep",
        canary.astGrep ? [canary.astGrep] : [],
        astGrepFired.get(canary.path) ?? [],
      ),
    ].filter((line) => line !== null);
    if (mismatches.length > 0) failures.push(`${canary.path}: ${mismatches.join("; ")}`);
  }
} finally {
  rmSync(checkoutDir, { recursive: true, force: true });
}

if (failures.length > 0) {
  console.error(`effect ban canaries: ${failures.length} of ${CANARIES.length} failed`);
  for (const failure of failures) console.error(`  ${failure}`);
  process.exit(1);
}
console.log(`effect ban canaries: ${CANARIES.length} passed`);
