import { type ChildProcess, execFile, spawn } from "node:child_process";
import { once } from "node:events";
import { resolve } from "node:path";
import { createInterface } from "node:readline";
import { promisify } from "node:util";

export const REPOSITORY_ROOT = resolve(__dirname, "..", "..", "..");

const BUILT_BINARY = resolve(
  process.env.E2E_BIN_DIR ?? resolve(REPOSITORY_ROOT, "bin"),
  "customcode",
);
const SERVER_SETTING_PREFIX = "CUSTOMCODE_";
const LISTENING_LINE = /^listening on \S+:(\d+), URL (\S+)$/;
const SETUP_LINK_LINE = /^setup link: (\S+)$/;

export type ServerOptions = {
  dataDirectory: string;
  binary?: string;
  port?: number;
  url?: string;
  dropDirectory?: string;
};

export class ServerExited extends Error {
  constructor(
    readonly exitCode: number | null,
    readonly stderr: string,
  ) {
    super(`the server exited with code ${exitCode} before it listened:\n${stderr}`);
  }
}

export function environmentWithoutServerSettings(): NodeJS.ProcessEnv {
  return Object.fromEntries(
    Object.entries(process.env).filter(
      ([name]) => !name.startsWith(SERVER_SETTING_PREFIX),
    ),
  );
}

class OutputLines {
  private readonly lines: string[] = [];
  private readonly waiting: Array<{
    pattern: RegExp;
    found: (match: RegExpMatchArray) => void;
    ended: (reason: Error) => void;
  }> = [];
  private end: Error | null = null;

  add(line: string) {
    this.lines.push(line);
    for (const waiter of [...this.waiting]) {
      const match = line.match(waiter.pattern);
      if (match) {
        this.waiting.splice(this.waiting.indexOf(waiter), 1);
        waiter.found(match);
      }
    }
  }

  close(reason: Error) {
    this.end = reason;
    for (const waiter of this.waiting.splice(0)) waiter.ended(reason);
  }

  firstMatch(pattern: RegExp): Promise<RegExpMatchArray> {
    for (const line of this.lines) {
      const match = line.match(pattern);
      if (match) return Promise.resolve(match);
    }
    if (this.end) return Promise.reject(this.end);
    return new Promise((found, ended) => {
      this.waiting.push({ pattern, found, ended });
    });
  }
}

export class RunningServer {
  constructor(
    readonly url: string,
    readonly port: number,
    readonly dataDirectory: string,
    private readonly process: ChildProcess,
    private readonly stdout: OutputLines,
  ) {}

  get origin(): string {
    return new URL(this.url).origin;
  }

  async setupLink(): Promise<string> {
    const match = await this.stdout.firstMatch(SETUP_LINK_LINE);
    return match[1];
  }

  async stop(): Promise<void> {
    if (this.process.exitCode !== null || this.process.signalCode !== null) return;
    const exited = once(this.process, "exit");
    this.process.kill("SIGTERM");
    await exited;
  }
}

export async function startServer(options: ServerOptions): Promise<RunningServer> {
  const settings = [
    "--data-dir",
    options.dataDirectory,
    "--port",
    String(options.port ?? 0),
  ];
  if (options.url) settings.push("--url", options.url);
  if (options.dropDirectory) settings.push("--drop-dir", options.dropDirectory);
  const child = spawn(options.binary ?? BUILT_BINARY, ["serve", ...settings], {
    env: environmentWithoutServerSettings(),
    stdio: ["ignore", "pipe", "pipe"],
  });
  const stdout = new OutputLines();
  createInterface({ input: child.stdout }).on("line", (line) => stdout.add(line));
  let stderr = "";
  child.stderr.setEncoding("utf8").on("data", (text: string) => {
    stderr += text;
  });
  child.once("error", (failure) => stdout.close(failure));
  child.once("close", (exitCode) => stdout.close(new ServerExited(exitCode, stderr)));
  const listening = await stdout.firstMatch(LISTENING_LINE);
  return new RunningServer(
    listening[2],
    Number(listening[1]),
    options.dataDirectory,
    child,
    stdout,
  );
}

export async function enrollCommandFor(
  server: RunningServer,
  machineName: string,
): Promise<string> {
  const printed = await promisify(execFile)(
    BUILT_BINARY,
    [
      "enroll-command",
      "--data-dir",
      server.dataDirectory,
      "--port",
      String(server.port),
      "--name",
      machineName,
    ],
    { env: environmentWithoutServerSettings() },
  );
  return printed.stdout.trim();
}
