const net = require("node:net");
const path = require("node:path");
const { spawn, execFileSync } = require("node:child_process");
const { chromium, expect } = require("@playwright/test");

const OWNER = { username: "owner", password: "correct horse battery staple" };
const PROJECT = "notes";
const DOCKER = process.env.REHEARSAL_DOCKER ?? "docker";
const SCREENSHOTS = path.resolve(__dirname, "..", "..", "web", "e2e-results");

function tunnelInto(container, port) {
  const forward = `exec 3<>/dev/tcp/127.0.0.1/${port}; cat <&3 & cat >&3; kill $! 2>/dev/null`;
  const server = net.createServer((socket) => {
    const child = spawn(DOCKER, ["exec", "-i", container, "bash", "-c", forward], {
      stdio: ["pipe", "pipe", "ignore"],
    });
    socket.pipe(child.stdin);
    child.stdout.pipe(socket);
    socket.on("error", () => child.kill());
    socket.on("close", () => child.kill());
    child.stdin.on("error", () => {});
    child.on("exit", () => socket.destroy());
  });
  return new Promise((resolve) => {
    server.once("error", () => server.listen(0, "127.0.0.1", () => resolve(server)));
    server.listen(port, "127.0.0.1", () => resolve(server));
  });
}

function inBoxAsTester(container, commandLine) {
  return execFileSync(
    DOCKER,
    ["exec", container, "sh", "/opt/rehearsal/in-box.sh", "tester_runs", commandLine],
    { encoding: "utf8" },
  );
}

function terminalText(page) {
  return page.getByTestId("terminal-pane").evaluate((pane) => {
    const terminal = pane.__terminal;
    if (!terminal) return "";
    const buffer = terminal.buffer.active;
    const lines = [];
    for (let y = 0; y < buffer.length; y++) {
      lines.push(buffer.getLine(y)?.translateToString(true) ?? "");
    }
    return lines.join("\n");
  });
}

async function typeLine(page, line) {
  await page.getByTestId("terminal-pane").click();
  await page.keyboard.type(line);
  await page.keyboard.press("Enter");
}

async function expectInTerminal(page, text) {
  await expect.poll(() => terminalText(page), { timeout: 20000 }).toContain(text);
}

async function createAccount(page, origin, setupLink) {
  await page.goto(origin + new URL(setupLink).pathname);
  const form = page.getByTestId("setup-form");
  await form.getByLabel("Username").fill(OWNER.username);
  await form.getByLabel("Password").fill(OWNER.password);
  await form.getByRole("button", { name: "Create account" }).click();
  await page.waitForURL(`${origin}/`);
  console.log("  ok: the setup link created the account and opened the workspace");
}

async function logIn(page, origin) {
  await page.goto(`${origin}/`);
  const form = page.getByTestId("login-form");
  await form.getByLabel("Username").fill(OWNER.username);
  await form.getByLabel("Password").fill(OWNER.password);
  await form.getByRole("button", { name: "Log in" }).click();
  await page.waitForURL(`${origin}/`);
  console.log("  ok: logged in with the account's password");
}

async function expectConnectedMachine(page, name) {
  const row = page.getByTestId("machine-row").filter({ hasText: name });
  await expect(row.getByTestId("machine-connected-dot")).toHaveAttribute(
    "title",
    "Outpost connected",
    { timeout: 30000 },
  );
  console.log(`  ok: Machine "${name}" is connected`);
}

async function openATerminalInANewProject(page) {
  await page.getByTestId("add-project").click();
  await page.getByLabel("Name", { exact: true }).fill(PROJECT);
  await page.getByLabel("Remote directory").fill("~");
  await page.getByRole("button", { name: "Add Project" }).click();
  await page.getByTestId("session-open-terminal").click();
  await expect(page.getByTestId("terminal-pane")).toBeVisible();
  await typeLine(page, "echo shell-of-$(id -un)-$((40+2))");
  await expectInTerminal(page, "shell-of-tester-42");
  await typeLine(page, "survivor=$((1200+34))");
  console.log("  ok: a Terminal opened in a new Project and its shell runs as tester");
}

async function reopenTheProject(page, origin) {
  await page.goto(`${origin}/`);
  await page.getByTestId("project-row").getByText(PROJECT).click();
  await expect(page.getByTestId("terminal-pane")).toBeVisible();
}

async function outpostRow(page) {
  const toggle = page.getByTestId("section-toggle-machine");
  if ((await toggle.getAttribute("aria-expanded")) === "false") await toggle.click();
  const row = page.getByTestId("machine-outpost").first();
  await expect(row).toBeVisible();
  return row;
}

const scenarios = {
  async first_run(page, origin, { setupLink, machine }) {
    await createAccount(page, origin, setupLink);
    await expectConnectedMachine(page, machine);
    await expect(page.getByTestId("session-next-action")).toHaveText(/Add a Project/);
    console.log('  ok: the empty state names "Add a Project" as the next action');
    await openATerminalInANewProject(page);
    const row = await outpostRow(page);
    await expect(page.getByTestId("machine-no-harness").first()).toContainText(
      "no Harness found",
    );
    console.log('  ok: the Machine reads "no Harness found" and the Terminal is a plain shell');
    await expect(row).toHaveText(`current · ${process.env.EXPECT_VERSION}`);
    console.log(`  ok: the Outpost row reads "${await row.textContent()}"`);
  },

  async try_out(page, origin, { setupLink, container }) {
    await createAccount(page, origin, setupLink);
    await expect(page.getByTestId("session-next-action")).toHaveText(/Enroll a Machine/);
    console.log('  ok: the empty state names "Enroll a Machine" as the next action');
    await page.getByTestId("session-next-action").click();
    await page.getByLabel("Machine name").fill("laptop");
    await page.getByRole("button", { name: "Create" }).click();
    const command = (await page.getByTestId("install-command").textContent()) ?? "";
    await expect(page.getByTestId("install-this-machine-only")).toBeVisible();
    console.log(`  ok: the dialog shows ${command.replace(/--token \S+/, "--token <token>")}`);
    console.log(inBoxAsTester(container, command).replace(/^/gm, "    | "));
    await expect(page.getByTestId("enroll-connected")).toBeVisible({ timeout: 30000 });
    await page.keyboard.press("Escape");
    await expectConnectedMachine(page, "laptop");
    await openATerminalInANewProject(page);
  },

  async after_server_upgrade(page, origin, { machine }) {
    await logIn(page, origin);
    await expectConnectedMachine(page, machine);
    await openATerminalInANewProject(page);
  },

  async outpost_follows(page, origin) {
    await logIn(page, origin);
    await reopenTheProject(page, origin);
    await typeLine(page, "echo same-shell-$survivor");
    await expectInTerminal(page, "same-shell-1234");
    console.log("  ok: the shell opened before the server upgrade is still running");
    const row = await outpostRow(page);
    await expect(row).toHaveText(`outdated · ${process.env.OLD_VERSION}`);
    console.log(`  ok: with a Terminal running the Outpost row reads "${await row.textContent()}"`);
    await page.getByTestId("machine-upgrade").first().click();
    await expect(page.getByTestId("upgrade-machine-running")).toHaveText(
      "1 running Terminal on this Machine ends with the restart; its pane offers Respawn.",
    );
    console.log(`  ok: the Upgrade confirmation says "${await page.getByTestId("upgrade-machine-running").textContent()}"`);
    await page.getByRole("button", { name: "Cancel" }).click();
    await typeLine(page, "exit");
    await expect(row).toHaveText(`current · ${process.env.EXPECT_VERSION}`, {
      timeout: 60000,
    });
    console.log(`  ok: after the last Terminal closed the Outpost row reads "${await row.textContent()}"`);
  },
};

async function main() {
  const [scenario, container, port, setupLink, machine] = process.argv.slice(2);
  const tunnel = await tunnelInto(container, Number(port));
  const origin = `http://localhost:${tunnel.address().port}`;
  console.log(`  browser at ${origin}, forwarded to 127.0.0.1:${port} of ${container}`);
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 1600, height: 1000 } });
  const foreign = [];
  page.on("request", (request) => {
    const url = request.url();
    if (!url.startsWith(origin) && !url.startsWith("data:") && !url.startsWith("blob:")) {
      foreign.push(url);
    }
  });
  let failed = false;
  try {
    await scenarios[scenario](page, origin, { setupLink, machine, container });
    if (foreign.length > 0) throw new Error(`requests left the origin: ${foreign.join(", ")}`);
    console.log("  ok: the browser asked no other host for anything");
  } catch (error) {
    failed = true;
    console.error(`FAILED: ${error.message}`);
    await page.screenshot({ path: path.join(SCREENSHOTS, `rehearsal-${scenario}.png`) });
  }
  await browser.close();
  tunnel.close();
  process.exit(failed ? 1 : 0);
}

main();
