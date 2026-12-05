import { once } from "node:events";
import {
  type AddressInfo,
  connect,
  createServer,
  type Server,
  type Socket,
} from "node:net";

const LOOPBACK = "127.0.0.1";
const OUTPOST_SOCKET_REQUEST = "GET /ws/outpost/";
const CONFIG_DIR_FETCH_REQUEST = "GET /outpost/config/";

export class Relay {
  private serverPort = 0;
  private outpostsAreCutOff = false;
  private configDirFetchesAreHeld = false;
  private readonly heldConfigDirFetches: (() => void)[] = [];
  private readonly connections = new Set<Socket>();
  private readonly outpostConnections = new Set<Socket>();

  private constructor(private readonly listener: Server) {
    listener.on("connection", (incoming) => this.relay(incoming));
  }

  static async listen(): Promise<Relay> {
    const listener = createServer();
    listener.listen(0, LOOPBACK);
    await once(listener, "listening");
    return new Relay(listener);
  }

  get url(): string {
    return `http://${LOOPBACK}:${(this.listener.address() as AddressInfo).port}`;
  }

  forwardTo(serverPort: number) {
    this.serverPort = serverPort;
  }

  cutOutpostsOff() {
    this.outpostsAreCutOff = true;
    for (const connection of this.outpostConnections) connection.destroy();
  }

  letOutpostsBackIn() {
    this.outpostsAreCutOff = false;
  }

  holdConfigDirFetches() {
    this.configDirFetchesAreHeld = true;
  }

  get heldConfigDirFetchCount(): number {
    return this.heldConfigDirFetches.length;
  }

  letConfigDirFetchesThrough() {
    this.configDirFetchesAreHeld = false;
    for (const forward of this.heldConfigDirFetches.splice(0)) forward();
  }

  async close(): Promise<void> {
    const closed = once(this.listener, "close");
    this.listener.close();
    for (const connection of this.connections) connection.destroy();
    await closed;
  }

  private relay(incoming: Socket) {
    this.track(incoming, this.connections);
    incoming.once("data", (firstBytes: Buffer) => {
      const fromAnOutpost = firstBytes
        .toString("latin1")
        .startsWith(OUTPOST_SOCKET_REQUEST);
      if (fromAnOutpost && this.outpostsAreCutOff) {
        incoming.destroy();
        return;
      }
      const forward = () => this.forward(incoming, firstBytes, fromAnOutpost);
      const fetchesAConfigDir = firstBytes
        .toString("latin1")
        .startsWith(CONFIG_DIR_FETCH_REQUEST);
      if (fetchesAConfigDir && this.configDirFetchesAreHeld) {
        incoming.pause();
        this.heldConfigDirFetches.push(forward);
        return;
      }
      forward();
    });
  }

  private forward(incoming: Socket, firstBytes: Buffer, fromAnOutpost: boolean) {
    const outgoing = connect(this.serverPort, LOOPBACK);
    this.track(outgoing, this.connections);
    if (fromAnOutpost) {
      this.track(incoming, this.outpostConnections);
      this.track(outgoing, this.outpostConnections);
    }
    incoming.on("close", () => outgoing.destroy());
    outgoing.on("close", () => incoming.destroy());
    outgoing.write(firstBytes);
    incoming.pipe(outgoing);
    outgoing.pipe(incoming);
    incoming.resume();
  }

  private track(connection: Socket, among: Set<Socket>) {
    among.add(connection);
    connection.on("error", () => connection.destroy());
    connection.on("close", () => among.delete(connection));
  }
}
