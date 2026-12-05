import { chmodSync, readFileSync, realpathSync } from "node:fs";
import { join } from "node:path";
import type { Locator, Page } from "@playwright/test";
import { createAccount } from "./support/account";
import type { Machine } from "./support/machine";
import { enrollCommandFor, type RunningServer } from "./support/server";
import { openTheFirstTerminal } from "./support/terminal";
import { expect, test } from "./support/test";

const HEALTHY_MACHINE = "laptop";
const BROKEN_MACHINE = "vm";
const PROJECT_NAME = "notes";
const CARRIED_DIRECTORY = "notes";
const CARRIED_PATH = `${CARRIED_DIRECTORY}/today.md`;
const FIRST_TEXT = "carried-first-1201";
const SECOND_TEXT = "carried-second-3402";
const HARNESSES = ["claude", "pi", "opencode", "codex", "antigravity"] as const;
const BROKEN_HARNESS = "codex";
const SPAWN_VARIABLES = {
  claude: "CLAUDE_CONFIG_DIR",
  pi: "PI_CODING_AGENT_DIR",
  opencode: "OPENCODE_CONFIG_DIR",
  codex: "CODEX_HOME",
} as const;
const CONTENT_HASH = /^[0-9a-f]{64}$/;
const READ_ONLY_DIRECTORY = 0o555;
const WRITABLE_DIRECTORY = 0o755;
const THREE_ATTEMPTS_WITH_THEIR_BACKOFF_MS = 30_000;
const TEST_TIMEOUT_MS = 120_000;

type Harness = (typeof HARNESSES)[number];
type BufferOfLines = {
  length: number;
  getLine(y: number): { translateToString(trimRight: boolean): string } | undefined;
};
type PaneWithItsTerminal = { __terminal?: { buffer: { active: BufferOfLines } } };

function configDir(machine: Machine, harness: Harness): string {
  return join(machine.home, ".customcode", harness);
}

function readOrEmpty(path: string): string {
  try {
    return readFileSync(path, "utf8");
  } catch {
    return "";
  }
}

function carriedText(machine: Machine, harness: Harness): string {
  return readOrEmpty(join(configDir(machine, harness), CARRIED_PATH));
}

function carriedTexts(machine: Machine): Record<Harness, string> {
  return Object.fromEntries(
    HARNESSES.map((harness) => [harness, carriedText(machine, harness)]),
  ) as Record<Harness, string>;
}

function appliedHashes(machine: Machine): Record<Harness, string> {
  return Object.fromEntries(
    HARNESSES.map((harness) => [
      harness,
      readOrEmpty(join(configDir(machine, harness), "hash")).trim(),
    ]),
  ) as Record<Harness, string>;
}

function harnessesStillAt(
  machine: Machine,
  earlier: Record<Harness, string>,
): Harness[] {
  const applied = appliedHashes(machine);
  return HARNESSES.filter((harness) => applied[harness] === earlier[harness]);
}

async function expectEveryHashToHaveMovedOn(
  machine: Machine,
  earlier: Record<Harness, string>,
  except: Harness[] = [],
): Promise<void> {
  await expect.poll(() => harnessesStillAt(machine, earlier)).toEqual(except);
}

function everyHarnessHolding(text: string): Record<Harness, string> {
  return Object.fromEntries(HARNESSES.map((harness) => [harness, text])) as Record<
    Harness,
    string
  >;
}

function machineRow(page: Page, name: string): Locator {
  return page.getByTestId("machine-row").filter({ hasText: name });
}

async function enrollAndConnect(
  server: RunningServer,
  machine: Machine,
  name: string,
): Promise<void> {
  const enrolling = await machine.run(await enrollCommandFor(server, name));
  expect(enrolling.stderr).toBe("");
  expect(enrolling.exitCode).toBe(0);
  machine.startOutpostInTheForeground();
}

async function openTheMachine(page: Page, name: string): Promise<Locator> {
  await machineRow(page, name).getByTitle("Machine setup").click();
  const view = page.getByTestId("machine-view");
  await expect(view).toContainText(name);
  return view;
}

async function expectConfigDirsCurrent(
  view: Locator,
  harnesses: readonly Harness[],
): Promise<void> {
  for (const harness of harnesses) {
    await expect(view.getByTestId(`machine-tool-config-dir-${harness}`)).toHaveText(
      "current",
      { timeout: THREE_ATTEMPTS_WITH_THEIR_BACKOFF_MS },
    );
  }
}

async function createTheCarriedFile(page: Page): Promise<void> {
  await page.getByTestId("open-rucksack").click();
  await expect(page.getByTestId("rucksack-view")).toBeVisible();
  await page.getByTestId("config-dir-add-shared").click();
  await page.getByTestId("config-dir-add-file-shared").click();
  await page.getByTestId("config-dir-new-name").fill(CARRIED_PATH);
  await page.getByTestId("config-dir-new-submit").click();
  await expect(page.getByTestId("config-dir-file-breadcrumb")).toContainText(
    "today.md",
  );
}

async function replaceTheTextAndSave(page: Page, text: string): Promise<void> {
  await page.getByTestId("config-dir-file-text").getByRole("textbox").click();
  await page.keyboard.press("ControlOrMeta+A");
  await page.keyboard.type(text);
  await expect(page.getByTestId("config-dir-file-dirty")).toBeVisible();
  await page.getByTestId("config-dir-file-save").click();
  await expect(page.getByTestId("config-dir-file-dirty")).toHaveCount(0);
}

function expectAntigravityLinkedAndMerged(machine: Machine): void {
  expect(realpathSync(join(machine.home, ".gemini", "config"))).toBe(
    realpathSync(configDir(machine, "antigravity")),
  );
  const merged = JSON.parse(
    readFileSync(
      join(machine.home, ".gemini", "antigravity-cli", "settings.json"),
      "utf8",
    ),
  );
  expect(merged.statusLine.command).toContain("statusline --harness antigravity");
}

async function openATerminalOn(page: Page, machineName: string): Promise<void> {
  await page.getByTestId("add-project").click();
  await page.getByLabel("Name", { exact: true }).fill(PROJECT_NAME);
  await page
    .getByLabel("Machine", { exact: true })
    .selectOption({ label: machineName });
  await page.getByLabel("Remote directory").fill("~");
  await page.getByRole("button", { name: "Add Project" }).click();
  await openTheFirstTerminal(page);
  await expect(page.getByTestId("terminal-pane")).toBeVisible();
}

function terminalTextWithoutLineWraps(page: Page): Promise<string> {
  return page.getByTestId("terminal-pane").evaluate((pane) => {
    const terminal = (pane as unknown as PaneWithItsTerminal).__terminal;
    if (!terminal) return "";
    const buffer = terminal.buffer.active;
    let text = "";
    for (let y = 0; y < buffer.length; y++) {
      text += buffer.getLine(y)?.translateToString(true) ?? "";
    }
    return text;
  });
}

async function typeLine(page: Page, line: string): Promise<void> {
  await page.getByTestId("terminal-pane").click();
  await page.keyboard.type(`${line}\n`);
}

test("a file saved in the Rucksack reaches two Machines, and one failing apply fails one Harness on one Machine", async ({
  page,
  server,
  machine: healthy,
  secondMachine: broken,
}) => {
  test.setTimeout(TEST_TIMEOUT_MS);
  await createAccount(page, server);
  await enrollAndConnect(server, healthy, HEALTHY_MACHINE);
  await enrollAndConnect(server, broken, BROKEN_MACHINE);
  await page.reload();
  await expectConfigDirsCurrent(await openTheMachine(page, HEALTHY_MACHINE), HARNESSES);
  await expectConfigDirsCurrent(await openTheMachine(page, BROKEN_MACHINE), HARNESSES);
  const hashesBeforeTheEdit = appliedHashes(healthy);
  expect(appliedHashes(broken)).toEqual(hashesBeforeTheEdit);

  await createTheCarriedFile(page);
  await expectEveryHashToHaveMovedOn(healthy, hashesBeforeTheEdit);
  await expectEveryHashToHaveMovedOn(broken, hashesBeforeTheEdit);
  const hashesOfTheEmptyFile = appliedHashes(healthy);
  expect(appliedHashes(broken)).toEqual(hashesOfTheEmptyFile);

  await replaceTheTextAndSave(page, FIRST_TEXT);
  await expectEveryHashToHaveMovedOn(healthy, hashesOfTheEmptyFile);
  await expectEveryHashToHaveMovedOn(broken, hashesOfTheEmptyFile);

  await expect
    .poll(() => carriedTexts(healthy))
    .toEqual(everyHarnessHolding(FIRST_TEXT));
  await expect
    .poll(() => carriedTexts(broken))
    .toEqual(everyHarnessHolding(FIRST_TEXT));
  const hashesAfterTheFirstSave = appliedHashes(healthy);
  expect(appliedHashes(broken)).toEqual(hashesAfterTheFirstSave);
  for (const harness of HARNESSES) {
    expect(hashesAfterTheFirstSave[harness]).toMatch(CONTENT_HASH);
  }
  expectAntigravityLinkedAndMerged(healthy);
  expectAntigravityLinkedAndMerged(broken);

  const unwritable = join(configDir(broken, BROKEN_HARNESS), CARRIED_DIRECTORY);
  chmodSync(unwritable, READ_ONLY_DIRECTORY);
  try {
    await replaceTheTextAndSave(page, SECOND_TEXT);
    await expectEveryHashToHaveMovedOn(healthy, hashesAfterTheFirstSave);
    await expectEveryHashToHaveMovedOn(broken, hashesAfterTheFirstSave, [
      BROKEN_HARNESS,
    ]);

    await expect
      .poll(() => carriedTexts(healthy))
      .toEqual(everyHarnessHolding(SECOND_TEXT));
    await expect
      .poll(() => carriedTexts(broken))
      .toEqual({ ...everyHarnessHolding(SECOND_TEXT), [BROKEN_HARNESS]: FIRST_TEXT });

    const onTheBrokenMachine = await openTheMachine(page, BROKEN_MACHINE);
    const failure = onTheBrokenMachine.getByTestId(
      `machine-config-dir-error-${BROKEN_HARNESS}`,
    );
    await expect(failure).toContainText(`failed · write ${CARRIED_PATH}`, {
      timeout: THREE_ATTEMPTS_WITH_THEIR_BACKOFF_MS,
    });
    await expect(failure).toContainText("permission denied");
    const untouched = HARNESSES.filter((harness) => harness !== BROKEN_HARNESS);
    await expectConfigDirsCurrent(onTheBrokenMachine, untouched);
    await expectConfigDirsCurrent(
      await openTheMachine(page, HEALTHY_MACHINE),
      HARNESSES,
    );

    const hashesAfterTheSecondSave = appliedHashes(healthy);
    for (const harness of HARNESSES) {
      expect(hashesAfterTheSecondSave[harness]).toMatch(CONTENT_HASH);
    }
    expect(appliedHashes(broken)).toEqual({
      ...hashesAfterTheSecondSave,
      [BROKEN_HARNESS]: hashesAfterTheFirstSave[BROKEN_HARNESS],
    });
  } finally {
    chmodSync(unwritable, WRITABLE_DIRECTORY);
  }

  await openATerminalOn(page, HEALTHY_MACHINE);
  const variables = Object.entries(SPAWN_VARIABLES);
  await typeLine(
    page,
    `echo spawned-with${variables.map(([, name]) => `:$${name}`).join("")}:end-$((40+2))`,
  );
  await expect
    .poll(() => terminalTextWithoutLineWraps(page))
    .toContain(
      `spawned-with${variables
        .map(([harness]) => `:${configDir(healthy, harness as Harness)}`)
        .join("")}:end-42`,
    );
  await typeLine(page, `cat "$${SPAWN_VARIABLES[BROKEN_HARNESS]}/${CARRIED_PATH}"`);
  await expect
    .poll(async () => (await terminalTextWithoutLineWraps(page)).split(SECOND_TEXT))
    .toHaveLength(2);
});
