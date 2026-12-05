import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test as base, expect } from "@playwright/test";
import { type Machine, prepareMachine } from "./machine";
import { Relay } from "./relay";
import { type RunningServer, type ServerOptions, startServer } from "./server";

type StartServer = (options?: Partial<ServerOptions>) => Promise<RunningServer>;

type Fixtures = {
  dataDirectory: string;
  startedServers: RunningServer[];
  startServer: StartServer;
  server: RunningServer;
  machine: Machine;
  secondMachine: Machine;
  relay: Relay;
  requestsElsewhere: string[];
  uncaughtPageErrors: string[];
};

const LOCAL_SCHEMES = ["data:", "blob:", "about:"];

async function useAMachineInItsOwnHome(
  use: (machine: Machine) => Promise<void>,
): Promise<void> {
  const directory = await mkdtemp(join(tmpdir(), "customcode-e2e-machine-"));
  const machine = await prepareMachine(directory);
  await use(machine);
  await machine.stop();
  await rm(directory, { recursive: true, force: true });
}

export const test = base.extend<Fixtures>({
  dataDirectory: async ({ browserName: _ }, use) => {
    const directory = await mkdtemp(join(tmpdir(), "customcode-e2e-"));
    await use(join(directory, "data"));
    await rm(directory, { recursive: true, force: true });
  },

  startedServers: async ({ browserName: _ }, use) => {
    const started: RunningServer[] = [];
    await use(started);
    await Promise.all(started.map((each) => each.stop()));
  },

  startServer: async ({ dataDirectory, startedServers }, use) => {
    await use(async (options = {}) => {
      const server = await startServer({ dataDirectory, ...options });
      startedServers.push(server);
      return server;
    });
  },

  server: async ({ startServer }, use) => {
    await use(await startServer());
  },

  machine: async ({ browserName: _ }, use) => {
    await useAMachineInItsOwnHome(use);
  },

  secondMachine: async ({ browserName: _ }, use) => {
    await useAMachineInItsOwnHome(use);
  },

  relay: async ({ browserName: _ }, use) => {
    const relay = await Relay.listen();
    await use(relay);
    await relay.close();
  },

  requestsElsewhere: [
    async ({ context, startedServers }, use) => {
      const elsewhere: string[] = [];
      const leavesTheServer = (target: string) => {
        const url = new URL(target);
        if (LOCAL_SCHEMES.includes(url.protocol)) return false;
        return !startedServers.some((server) => new URL(server.url).host === url.host);
      };
      await context.route(
        (url) => leavesTheServer(url.href),
        async (route) => {
          elsewhere.push(route.request().url());
          await route.abort();
        },
      );
      context.on("page", (page) => {
        page.on("websocket", (socket) => {
          if (leavesTheServer(socket.url())) elsewhere.push(socket.url());
        });
      });
      await use(elsewhere);
      expect(elsewhere, "requests that left the server's origin").toEqual([]);
    },
    { auto: true },
  ],

  uncaughtPageErrors: [
    async ({ context }, use) => {
      const thrown: string[] = [];
      context.on("weberror", (failure) => thrown.push(String(failure.error())));
      await use(thrown);
      expect(thrown, "uncaught errors in the page").toEqual([]);
    },
    { auto: true },
  ],
});

export { expect };
