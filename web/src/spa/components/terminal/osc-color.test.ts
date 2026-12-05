import { describe, expect, it, vi } from "vitest";
import { createOscColorScanner, toOscColor } from "./osc-color";

const encode = (text: string) => new TextEncoder().encode(text);

const LIGHT = { background: "#f8fafc", foreground: "#1c2530" };

function scan(...chunks: string[]) {
  const replies: string[] = [];
  const scanner = createOscColorScanner({
    colors: () => LIGHT,
    reply: (data) => replies.push(data),
  });
  for (const chunk of chunks) scanner.scan(encode(chunk));
  return { replies, scanner };
}

describe("toOscColor", () => {
  it("doubles each channel into xterm's 16-bit reply form", () => {
    expect(toOscColor("#f8fafc")).toBe("rgb:f8f8/fafa/fcfc");
    expect(toOscColor("#0d1015")).toBe("rgb:0d0d/1010/1515");
  });

  it("expands the three-digit shorthand", () => {
    expect(toOscColor("#fff")).toBe("rgb:ffff/ffff/ffff");
  });

  it("reads a functional colour, whatever separators it was written with", () => {
    expect(toOscColor("rgb(248, 250, 252)")).toBe("rgb:f8f8/fafa/fcfc");
    expect(toOscColor("rgb(248 250 252)")).toBe("rgb:f8f8/fafa/fcfc");
  });

  it("refuses a colour it cannot read rather than guess", () => {
    expect(toOscColor("oklch(0.98 0.005 250)")).toBeNull();
    expect(toOscColor("")).toBeNull();
    expect(toOscColor("#12345")).toBeNull();
  });
});

describe("createOscColorScanner — colour queries", () => {
  it("answers the background query Claude Code sends", () => {
    expect(scan("\x1b]11;?\x07").replies).toEqual(["\x1b]11;rgb:f8f8/fafa/fcfc\x07"]);
  });

  it("answers the foreground query too", () => {
    expect(scan("\x1b]10;?\x07").replies).toEqual(["\x1b]10;rgb:1c1c/2525/3030\x07"]);
  });

  it("echoes the caller's own terminator", () => {
    expect(scan("\x1b]11;?\x1b\\").replies).toEqual([
      "\x1b]11;rgb:f8f8/fafa/fcfc\x1b\\",
    ]);
  });

  it("answers a query surrounded by ordinary output", () => {
    expect(scan(`hello\r\n\x1b]11;?\x07world\r\n`).replies).toHaveLength(1);
  });

  it("reassembles a query split across chunks", () => {
    const whole = "\x1b]11;?\x07";
    for (let cut = 1; cut < whole.length; cut++) {
      expect(scan(whole.slice(0, cut), whole.slice(cut)).replies).toEqual([
        "\x1b]11;rgb:f8f8/fafa/fcfc\x07",
      ]);
    }
  });

  it("answers with the colours of the moment, not the ones at creation", () => {
    let colors = { background: "#0d1015", foreground: "#c9d1d9" };
    const replies: string[] = [];
    const scanner = createOscColorScanner({
      colors: () => colors,
      reply: (data) => replies.push(data),
    });
    scanner.scan(encode("\x1b]11;?\x07"));
    colors = LIGHT;
    scanner.scan(encode("\x1b]11;?\x07"));
    expect(replies).toEqual([
      "\x1b]11;rgb:0d0d/1010/1515\x07",
      "\x1b]11;rgb:f8f8/fafa/fcfc\x07",
    ]);
  });

  it("leaves an OSC 10/11 *set* to the emulator", () => {
    expect(scan("\x1b]11;#ff0000\x07").replies).toEqual([]);
  });

  it("leaves other OSC sequences alone", () => {
    expect(
      scan("\x1b]0;a title\x07\x1b]52;c;aGk=\x07\x1b]8;;https://x\x07").replies,
    ).toEqual([]);
  });

  it("keeps working after an OSC too long to be a query", () => {
    const { replies } = scan(`\x1b]52;c;${"A".repeat(200_000)}\x07`, "\x1b]11;?\x07");
    expect(replies).toEqual(["\x1b]11;rgb:f8f8/fafa/fcfc\x07"]);
  });

  it("recovers when an ESC restarts the introducer mid-sequence", () => {
    expect(scan("\x1b\x1b]11;?\x07").replies).toHaveLength(1);
    expect(scan("\x1b]11;\x1b]11;?\x07").replies).toHaveLength(1);
  });

  it("never buffers past an unterminated sequence", () => {
    expect(scan("\x1b]11;", "\x1b]11;?\x07").replies).toHaveLength(1);
  });
});

describe("what Claude Code actually does with the reply", () => {
  // biome-ignore lint/suspicious/noControlCharactersInRegex: ESC is the point — copied byte-for-byte from Claude Code, and rewriting it would stop pinning what it parses.
  const CLAUDE_CODE_2_1_220_OSC_RESPONSE = /^\x1b\](\d+);(.*?)(?:\x07|\x1b\\)/;
  const CLAUDE_CODE_2_1_220_RGB =
    /^rgba?:([0-9a-f]{1,4})\/([0-9a-f]{1,4})\/([0-9a-f]{1,4})/i;
  // biome-ignore lint/suspicious/noControlCharactersInRegex: as above — verbatim from Claude Code.
  const THEME_NOTIFY = /^\x1b\[\?997;([12])n$/;

  function resolveTheme(reply: string): "light" | "dark" | null {
    const response = CLAUDE_CODE_2_1_220_OSC_RESPONSE.exec(reply);
    if (!response || response[1] !== "11") return null;
    const rgb = CLAUDE_CODE_2_1_220_RGB.exec(response[2]);
    if (!rgb) return null;
    const [r, g, b] = rgb
      .slice(1)
      .map((hex) => parseInt(hex, 16) / (16 ** hex.length - 1));
    return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.5 ? "light" : "dark";
  }

  it("resolves the light pane to light", () => {
    const { replies } = scan("\x1b]11;?\x07");
    expect(resolveTheme(replies[0])).toBe("light");
  });

  it("resolves the dark pane to dark", () => {
    const replies: string[] = [];
    const scanner = createOscColorScanner({
      colors: () => ({ background: "#0d1015", foreground: "#c9d1d9" }),
      reply: (data) => replies.push(data),
    });
    scanner.scan(encode("\x1b]11;?\x07"));
    expect(resolveTheme(replies[0])).toBe("dark");
  });

  it("sends a theme notification it recognises, the right way round", () => {
    const { scanner } = scan("\x1b[?2031h");
    expect(THEME_NOTIFY.exec(scanner.themeNotification("dark") ?? "")?.[1]).toBe("1");
    expect(THEME_NOTIFY.exec(scanner.themeNotification("light") ?? "")?.[1]).toBe("2");
  });
});

describe("createOscColorScanner — theme notifications", () => {
  it("stays silent until the app enables DEC 2031", () => {
    const { scanner } = scan("some output\r\n");
    expect(scanner.themeNotification("light")).toBeNull();
  });

  it("reports light and dark once the app has enabled 2031", () => {
    const { scanner } = scan("\x1b[?2031h");
    expect(scanner.themeNotification("dark")).toBe("\x1b[?997;1n");
    expect(scanner.themeNotification("light")).toBe("\x1b[?997;2n");
  });

  it("sees 2031 enabled inside a list of modes", () => {
    const { scanner } = scan("\x1b[?1049;2004;2031h");
    expect(scanner.themeNotification("light")).toBe("\x1b[?997;2n");
  });

  it("falls silent again when the app disables it", () => {
    const { scanner } = scan("\x1b[?2031h", "output", "\x1b[?2031l");
    expect(scanner.themeNotification("light")).toBeNull();
  });

  it("is not fooled by other modes or by a query for the mode", () => {
    const { scanner } = scan("\x1b[?1049h\x1b[?2004h\x1b[?2031$p");
    expect(scanner.themeNotification("light")).toBeNull();
  });

  it("tracks the mode across a chunk boundary", () => {
    const { scanner } = scan("\x1b[?20", "31h");
    expect(scanner.themeNotification("light")).toBe("\x1b[?997;2n");
  });

  it("keeps tracking modes after a colour query", () => {
    const replies = vi.fn();
    const scanner = createOscColorScanner({ colors: () => LIGHT, reply: replies });
    scanner.scan(encode("\x1b]11;?\x07\x1b[?2031h"));
    expect(replies).toHaveBeenCalledOnce();
    expect(scanner.themeNotification("dark")).toBe("\x1b[?997;1n");
  });
});
