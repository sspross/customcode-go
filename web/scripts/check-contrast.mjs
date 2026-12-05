// The palettes mirror index.css by hand (parsing custom properties out of it is
// brittle): when a token moves there, move it here and re-run. `--summary` prints
// the worst-case table transcribed into docs/design/design-system.md.

function srgbToLinear(channel) {
  const c = channel / 255;
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
}

function relativeLuminance(hex) {
  const h = hex.replace("#", "");
  const r = Number.parseInt(h.slice(0, 2), 16);
  const g = Number.parseInt(h.slice(2, 4), 16);
  const b = Number.parseInt(h.slice(4, 6), 16);
  return (
    0.2126 * srgbToLinear(r) + 0.7152 * srgbToLinear(g) + 0.0722 * srgbToLinear(b)
  );
}

function contrast(fg, bg) {
  const l1 = relativeLuminance(fg);
  const l2 = relativeLuminance(bg);
  const [lighter, darker] = l1 >= l2 ? [l1, l2] : [l2, l1];
  return (lighter + 0.05) / (darker + 0.05);
}

const DARK = {
  background: "#0b0d10",
  panel: "#0e1116",
  well: "#0b0e12",
  pane: "#0d1015",
  surface: "#12161c",
  raised: "#151a21",
  hover: "#1a212b",
  selected: "#141922",
  "header-focus": "#232d3b",
  border: "#1b212a",
  edge: "#232b35",
  "edge-hover": "#2e3a48",
  foreground: "#c9d1d9",
  bright: "#e6edf3",
  mid: "#aeb9c6",
  muted: "#9aa4b2",
  dim: "#8d97a5",
  faint: "#838d9b",
  "header-idle": "#8d97a5",
  attention: "#e8a33d",
  waiting: "#b18cff",
  working: "#4c9eeb",
  absent: "#5a6472",
  danger: "#e5766a",
  ok: "#57ab5a",
  "danger-hover": "#2a1518",
  primary: "#274a73",
  "primary-edge": "#3d6fa3",
  "primary-foreground": "#dce8f5",
  "family-fable": "#b18cff",
  "family-mythos": "#e27dd0",
  "family-opus": "#e8a33d",
  "family-sonnet": "#4c9eeb",
  "family-haiku": "#63cfa0",
  "family-gemini": "#5cc8e0",
  "family-unknown": "#8d97a5",
};

const LIGHT = {
  background: "#eceff3",
  panel: "#f1f4f7",
  well: "#e6eaef",
  pane: "#f8fafc",
  surface: "#ffffff",
  raised: "#f4f6f9",
  hover: "#e5eaf0",
  selected: "#e8edf3",
  "header-focus": "#dde5ee",
  border: "#d8dee6",
  edge: "#c4ccd6",
  "edge-hover": "#aab4c1",
  foreground: "#1c2530",
  bright: "#0f141a",
  mid: "#2c3742",
  muted: "#4a5460",
  dim: "#545d6a",
  faint: "#5b6470",
  "header-idle": "#545d6a",
  attention: "#9a6a00",
  waiting: "#6d3fd4",
  working: "#1a68c4",
  absent: "#6b7280",
  danger: "#c1362c",
  ok: "#2e7d33",
  "danger-hover": "#fbeae8",
  primary: "#2b6cb0",
  "primary-edge": "#3f7cc0",
  "primary-foreground": "#ffffff",
  "family-fable": "#6d3fd4",
  "family-mythos": "#b0348f",
  "family-opus": "#9a6a00",
  "family-sonnet": "#1a68c4",
  "family-haiku": "#0c7a52",
  "family-gemini": "#0a7389",
  "family-unknown": "#545d6a",
};

const CONTENT_SURFACES = ["background", "panel", "surface", "well", "pane"];

const TEXT_CHECKS = [
  { role: "bright", target: 7.0, on: [...CONTENT_SURFACES, "raised", "hover", "selected"] },
  { role: "foreground", target: 7.0, on: CONTENT_SURFACES },
  { role: "mid", target: 7.0, on: [...CONTENT_SURFACES, "raised"] },
  { role: "muted", target: 4.5, on: ["background", "panel", "surface"] },
  { role: "dim", target: 4.5, on: ["background", "panel", "surface", "well", "raised", "hover", "selected"] },
  { role: "faint", target: 4.5, on: ["background", "panel", "surface", "well"] },
  // The unfocused header's background is `surface`.
  { role: "header-idle", target: 4.5, on: ["surface"] },
  { role: "danger", target: 4.5, on: ["surface", "pane", "well"] },
  { role: "ok", target: 4.5, on: ["surface", "panel"] },
  { role: "attention", target: 4.5, on: ["surface", "pane"] },
  { role: "family-fable", target: 4.5, on: ["surface"] },
  { role: "family-mythos", target: 4.5, on: ["surface"] },
  { role: "family-opus", target: 4.5, on: ["surface"] },
  { role: "family-sonnet", target: 4.5, on: ["surface"] },
  { role: "family-haiku", target: 4.5, on: ["surface"] },
  { role: "family-gemini", target: 4.5, on: ["surface"] },
  { role: "family-unknown", target: 4.5, on: ["surface"] },
];

// Glyphs pair colour with shape and motion, so the 3:1 graphical bar applies.
const GLYPH_CHECKS = [
  { role: "waiting", target: 3.0, on: ["surface", "panel"] },
  { role: "working", target: 3.0, on: ["surface", "panel"] },
  { role: "absent", target: 3.0, on: ["surface", "panel"] },
];

const PAIR_CHECKS = [
  { fg: "primary-foreground", bg: "primary", target: 4.5, label: "primary button label" },
];

function runTheme(name, palette) {
  const rows = [];
  let failed = 0;

  const check = (role, bg, target, kind) => {
    const ratio = contrast(palette[role], palette[bg]);
    const pass = ratio >= target;
    if (!pass) failed += 1;
    rows.push({ kind, role, bg, ratio, target, pass });
  };

  for (const c of TEXT_CHECKS) for (const bg of c.on) check(c.role, bg, c.target, "text");
  for (const c of GLYPH_CHECKS) for (const bg of c.on) check(c.role, bg, c.target, "glyph");
  for (const c of PAIR_CHECKS) {
    const ratio = contrast(palette[c.fg], palette[c.bg]);
    const pass = ratio >= c.target;
    if (!pass) failed += 1;
    rows.push({ kind: "pair", role: c.fg, bg: c.bg, ratio, target: c.target, pass });
  }

  console.log(`\n=== ${name} ===`);
  for (const r of rows) {
    const mark = r.pass ? "ok  " : "FAIL";
    console.log(
      `  ${mark} ${r.role.padEnd(20)} on ${r.bg.padEnd(14)} ${r.ratio.toFixed(2)}:1  (>=${r.target})`,
    );
  }
  return failed;
}

function worstRatios(palette, roles, surfaces) {
  const out = {};
  for (const role of roles) {
    let worst = Infinity;
    let worstOn = "";
    for (const s of surfaces) {
      const r = contrast(palette[role], palette[s]);
      if (r < worst) {
        worst = r;
        worstOn = s;
      }
    }
    out[role] = { ratio: worst, on: worstOn };
  }
  return out;
}

const darkFails = runTheme("DARK", DARK);
const lightFails = runTheme("LIGHT", LIGHT);

if (process.argv.includes("--summary")) {
  const textRoles = ["bright", "foreground", "mid", "muted", "dim", "faint"];
  const surfaces = ["background", "panel", "surface", "well", "pane"];
  for (const [name, pal] of [["DARK", DARK], ["LIGHT", LIGHT]]) {
    console.log(`\n--- ${name} worst-case text ratios (over ${surfaces.join("/")}) ---`);
    const w = worstRatios(pal, textRoles, surfaces);
    for (const role of textRoles) {
      console.log(
        `  ${role.padEnd(12)} ${w[role].ratio.toFixed(2)}:1  (worst on ${w[role].on})`,
      );
    }
  }
}

const total = darkFails + lightFails;
console.log(`\n${total === 0 ? "ALL PASS" : `${total} FAILURES`}`);
process.exit(total === 0 ? 0 : 1);
