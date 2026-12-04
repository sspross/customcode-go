import { createHmac } from "node:crypto";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";

const DATABASE_FILE = "customcode.db";
const TOKEN_PURPOSE = "terminal-token:";

export function tokenOfTheOnlyTerminal(dataDirectory: string): string | null {
  const database = new DatabaseSync(join(dataDirectory, DATABASE_FILE), {
    readOnly: true,
  });
  try {
    const terminals = database.prepare("SELECT id FROM terminal").all();
    const secret = database
      .prepare("SELECT value FROM setting WHERE key = 'server_secret'")
      .get();
    if (terminals.length !== 1 || !secret) return null;
    return createHmac("sha256", String(secret.value))
      .update(`${TOKEN_PURPOSE}${terminals[0].id}`)
      .digest("hex");
  } finally {
    database.close();
  }
}
