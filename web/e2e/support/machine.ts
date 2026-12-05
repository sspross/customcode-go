import { type ChildProcess, spawn } from "node:child_process";
import { once } from "node:events";
import { existsSync } from "node:fs";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { environmentWithoutServerSettings } from "./server";

const SERVICE_MANAGERS = ["systemctl", "loginctl", "launchctl"];
const SESSION_VARIABLES_OF_THE_REAL_USER = [
  "XDG_RUNTIME_DIR",
  "XDG_CONFIG_HOME",
  "DBUS_SESSION_BUS_ADDRESS",
];
const PLAIN_SHELL = "/bin/sh";
const PATH_WITHOUT_THE_DEVELOPERS_HARNESS_CLIS = "/usr/bin:/bin:/usr/sbin:/sbin";
const EXECUTABLE = 0o755;

export type CommandResult = { exitCode: number | null; stdout: string; stderr: string };

export class RunningOutpost {
  private readonly lines: string[] = [];

  constructor(private readonly process: ChildProcess) {
    if (process.stderr) {
      createInterface({ input: process.stderr }).on("line", (line) =>
        this.lines.push(line),
      );
    }
  }

  logged(pattern: RegExp): string[] {
    return this.lines.filter((line) => pattern.test(line));
  }

  log(): string {
    return this.lines.join("\n");
  }

  get exitCode(): number | null {
    return this.process.exitCode;
  }

  async stop(): Promise<void> {
    if (this.process.exitCode !== null || this.process.signalCode !== null) return;
    const exited = once(this.process, "exit");
    this.process.kill("SIGTERM");
    await exited;
  }
}

export class Machine {
  private readonly outposts: RunningOutpost[] = [];

  constructor(
    readonly home: string,
    private readonly serviceManagerStandIns: string,
    private readonly serviceManagerCallLog: string,
  ) {}

  get outpostBinary(): string {
    return join(this.home, ".customcode", "outpost", "outpost");
  }

  get outpostConfig(): string {
    return join(this.home, ".customcode", "outpost", "config.json");
  }

  private environment(): NodeJS.ProcessEnv {
    const environment = environmentWithoutServerSettings();
    for (const name of SESSION_VARIABLES_OF_THE_REAL_USER) delete environment[name];
    return {
      ...environment,
      HOME: this.home,
      SHELL: PLAIN_SHELL,
      PATH: `${this.serviceManagerStandIns}:${PATH_WITHOUT_THE_DEVELOPERS_HARNESS_CLIS}`,
    };
  }

  async run(commandLine: string): Promise<CommandResult> {
    const child = spawn(PLAIN_SHELL, ["-c", commandLine], {
      cwd: this.home,
      env: this.environment(),
      stdio: ["ignore", "pipe", "pipe"],
    });
    let stdout = "";
    let stderr = "";
    child.stdout.setEncoding("utf8").on("data", (text: string) => {
      stdout += text;
    });
    child.stderr.setEncoding("utf8").on("data", (text: string) => {
      stderr += text;
    });
    const [exitCode] = await once(child, "close");
    return { exitCode, stdout, stderr };
  }

  async serviceManagerCalls(): Promise<string[]> {
    if (!existsSync(this.serviceManagerCallLog)) return [];
    const log = await readFile(this.serviceManagerCallLog, "utf8");
    return log.split("\n").filter((line) => line !== "");
  }

  startOutpostInTheForeground(): RunningOutpost {
    const outpost = new RunningOutpost(
      spawn(this.outpostBinary, ["run"], {
        cwd: this.home,
        env: this.environment(),
        stdio: ["ignore", "ignore", "pipe"],
      }),
    );
    this.outposts.push(outpost);
    return outpost;
  }

  async stop(): Promise<void> {
    await Promise.all(this.outposts.map((each) => each.stop()));
  }
}

export async function prepareMachine(directory: string): Promise<Machine> {
  const home = join(directory, "home");
  const standIns = join(directory, "service-managers");
  const callLog = join(directory, "service-manager-calls");
  await mkdir(home, { recursive: true });
  await mkdir(standIns, { recursive: true });
  const standIn = [
    "#!/bin/sh",
    `echo "$(basename "$0") $*" >> '${callLog}'`,
    `[ "$(basename "$0")" = launchctl ] && [ "$1" != print ] && exit 0`,
    "exit 1",
    "",
  ].join("\n");
  for (const name of SERVICE_MANAGERS) {
    await writeFile(join(standIns, name), standIn, { mode: EXECUTABLE });
  }
  return new Machine(home, standIns, callLog);
}
