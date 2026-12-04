import type { ResolvedTheme } from "@/workspace/theme";

const ESC = 0x1b;
const BEL = 0x07;
const BACKSLASH = 0x5c;
const OSC_INTRODUCER = 0x5d;
const CSI_INTRODUCER = 0x5b;
const CSI_SET = 0x68;
const CSI_RESET = 0x6c;

const MAX_PAYLOAD_CHARS = 64;

const THEME_NOTIFY_MODE = 2031;
const THEME_REPORT_DARK = "\x1b[?997;1n";
const THEME_REPORT_LIGHT = "\x1b[?997;2n";

function isCsiFinalByte(byte: number): boolean {
  return byte >= 0x40 && byte <= 0x7e;
}

export interface TerminalColors {
  background: string;
  foreground: string;
}

export interface OscColorScanner {
  scan: (chunk: Uint8Array) => void;
  themeNotification: (theme: ResolvedTheme) => string | null;
}

export interface OscColorScannerOptions {
  colors: () => TerminalColors;
  reply: (data: string) => void;
}

export function toOscColor(css: string): string | null {
  const channels = parseChannels(css.trim());
  if (!channels) return null;
  const hex = (value: number) => value.toString(16).padStart(2, "0").repeat(2);
  return `rgb:${channels.map(hex).join("/")}`;
}

function parseChannels(css: string): [number, number, number] | null {
  const short = /^#([0-9a-f])([0-9a-f])([0-9a-f])$/i.exec(css);
  if (short) {
    const [r, g, b] = short.slice(1).map((digit) => parseInt(digit + digit, 16));
    return [r, g, b];
  }
  const long = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(css);
  if (long) {
    const [r, g, b] = long.slice(1).map((pair) => parseInt(pair, 16));
    return [r, g, b];
  }
  const functional = /^rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)/i.exec(css);
  if (functional) {
    const channels = functional.slice(1).map((value) => Math.round(Number(value)));
    if (channels.some((value) => !Number.isFinite(value) || value < 0 || value > 255)) {
      return null;
    }
    const [r, g, b] = channels;
    return [r, g, b];
  }
  return null;
}

type State = "ground" | "esc" | "osc" | "osc-esc" | "csi";

export function createOscColorScanner({
  colors,
  reply,
}: OscColorScannerOptions): OscColorScanner {
  let state: State = "ground";
  let payload = "";
  let overflow = false;
  let themeNotifyEnabled = false;

  const afterEsc = (byte: number) => {
    payload = "";
    overflow = false;
    if (byte === OSC_INTRODUCER) state = "osc";
    else if (byte === CSI_INTRODUCER) state = "csi";
    else state = byte === ESC ? "esc" : "ground";
  };

  const append = (byte: number) => {
    if (payload.length >= MAX_PAYLOAD_CHARS) {
      overflow = true;
      return;
    }
    payload += String.fromCharCode(byte);
  };

  const finishOsc = (terminator: string) => {
    const query = overflow ? null : /^(10|11);\?$/.exec(payload);
    if (query) {
      const code = Number(query[1]);
      const { background, foreground } = colors();
      const answer = toOscColor(code === 11 ? background : foreground);
      if (answer) reply(`\x1b]${code};${answer}${terminator}`);
    }
    state = "ground";
  };

  const finishCsi = (final: number) => {
    state = "ground";
    if (overflow || (final !== CSI_SET && final !== CSI_RESET)) return;
    const modes = /^\?([\d;]+)$/.exec(payload);
    if (!modes) return;
    if (!modes[1].split(";").includes(String(THEME_NOTIFY_MODE))) return;
    themeNotifyEnabled = final === CSI_SET;
  };

  return {
    scan(chunk: Uint8Array) {
      for (const byte of chunk) {
        switch (state) {
          case "ground":
            if (byte === ESC) state = "esc";
            break;
          case "esc":
            afterEsc(byte);
            break;
          case "osc":
            if (byte === BEL) finishOsc("\x07");
            else if (byte === ESC) state = "osc-esc";
            else append(byte);
            break;
          case "osc-esc":
            if (byte === BACKSLASH) finishOsc("\x1b\\");
            else afterEsc(byte);
            break;
          case "csi":
            if (isCsiFinalByte(byte)) finishCsi(byte);
            else append(byte);
            break;
        }
      }
    },

    themeNotification(theme: ResolvedTheme) {
      if (!themeNotifyEnabled) return null;
      return theme === "dark" ? THEME_REPORT_DARK : THEME_REPORT_LIGHT;
    },
  };
}
