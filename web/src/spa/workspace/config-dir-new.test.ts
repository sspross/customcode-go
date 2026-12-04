import { describe, expect, it } from "vitest";
import type { ConfigDirFile, MachineLocalPaths } from "@/api/types";
import { configDirFile } from "@/workspace/config-dir-fixture";
import {
  createVerdict,
  folderFirstFileError,
  folderFirstFilePath,
  newFilePathError,
  newSkillNameError,
  newSkillTemplate,
  pathIsTaken,
  skillCommand,
  skillNameOfFolder,
} from "@/workspace/config-dir-new";
import type { ConfigSection } from "@/workspace/config-section";
import serverConfigPaths from "../../../../internal/configpath/path_error.go?raw";

const MACHINE_LOCAL: MachineLocalPaths = {
  filenames: [".credentials.json", "auth.json", "trust.json"],
  root_filenames: ["config.json", ".migrated"],
  filename_suffixes: [".sqlite", ".sqlite-wal"],
  directory_prefixes: ["sessions/", "skills/.system/"],
};
const pathError = (path: string) => newFilePathError(path, MACHINE_LOCAL);

describe("newFilePathError", () => {
  it("accepts an ordinary path inside the tree", () => {
    expect(pathError("NOTES.md")).toBeNull();
    expect(pathError("skills/mine/SKILL.md")).toBeNull();
    expect(pathError(".claude-hooks/on-start.sh")).toBeNull();
    expect(pathError("sessions-notes.md")).toBeNull();
    expect(pathError("notes/sessions/one.md")).toBeNull();
    expect(pathError("my-auth.json")).toBeNull();
  });

  it("refuses the ways a path could name a file outside the tree", () => {
    expect(pathError("../outside.md")).toMatch(/\.\./);
    expect(pathError("skills/../../etc/passwd")).toMatch(/\.\./);
    expect(pathError("/etc/passwd")).toMatch(/relative/);
    expect(pathError("skills\\mine\\SKILL.md")).toMatch(/backslash/);
  });

  it("refuses empty segments however they arise", () => {
    expect(pathError("skills//SKILL.md")).not.toBeNull();
    expect(pathError("skills/./SKILL.md")).not.toBeNull();
    expect(pathError("skills/")).not.toBeNull();
  });

  it("asks for a path rather than complaining about an empty one", () => {
    expect(pathError("")).toBe("Give the file a path.");
    expect(pathError("   ")).toBe("Give the file a path.");
  });

  it("refuses content the payload never carries", () => {
    expect(pathError("skills/mine/__pycache__/x.md")).not.toBeNull();
    expect(pathError("skills/mine/helper.pyc")).not.toBeNull();
  });

  it("refuses every served Machine-local name, at any depth", () => {
    for (const name of MACHINE_LOCAL.filenames) {
      expect(pathError(name)).not.toBeNull();
      expect(pathError(`nested/${name}`)).not.toBeNull();
    }
  });

  it("refuses a served directory prefix, directory and bare name alike", () => {
    for (const prefix of MACHINE_LOCAL.directory_prefixes) {
      expect(pathError(`${prefix}one.json`)).not.toBeNull();
      expect(pathError(`${prefix}deep/one.json`)).not.toBeNull();
      expect(pathError(prefix.slice(0, -1))).not.toBeNull();
    }
  });

  it("refuses a served root filename at the root and nowhere below it", () => {
    for (const name of MACHINE_LOCAL.root_filenames) {
      expect(pathError(name)).toMatch(/root is Machine-local/);
      expect(pathError(`${name}/notes.md`)).not.toBeNull();
      expect(pathError(`skills/mine/${name}`)).toBeNull();
      expect(pathError(`rules/${name}`)).toBeNull();
    }
    expect(pathError("mcp_config.json")).toBeNull();
  });

  it("refuses a served filename suffix, whatever the version number before it", () => {
    for (const suffix of MACHINE_LOCAL.filename_suffixes) {
      expect(pathError(`state_5${suffix}`)).not.toBeNull();
      expect(pathError(`state_9${suffix}`)).not.toBeNull();
      expect(pathError(`nested/logs_2${suffix}`)).not.toBeNull();
    }
    expect(pathError("sqlite-notes.md")).toBeNull();
  });

  it("warns about nothing the listing did not name", () => {
    const nothingReserved = {
      filenames: [],
      root_filenames: [],
      filename_suffixes: [],
      directory_prefixes: [],
    };
    expect(newFilePathError("auth.json", nothingReserved)).toBeNull();
    expect(newFilePathError("sessions/one.json", nothingReserved)).toBeNull();
    expect(newFilePathError("state_5.sqlite", nothingReserved)).toBeNull();
    expect(newFilePathError("config.json", nothingReserved)).toBeNull();
  });

  it("refuses a path longer than the column", () => {
    expect(pathError("x".repeat(501))).toMatch(/500/);
    expect(pathError("x".repeat(500))).toBeNull();
  });

  it("judges the trimmed path, since a pasted path carries whitespace", () => {
    expect(pathError("  NOTES.md  ")).toBeNull();
  });
});

describe("newSkillNameError", () => {
  it("accepts a name that can be a / command", () => {
    expect(newSkillNameError("my-skill")).toBeNull();
    expect(newSkillNameError("tdd2")).toBeNull();
  });

  it("refuses anything Claude Code would not accept as a command", () => {
    expect(newSkillNameError("My Skill")).not.toBeNull();
    expect(newSkillNameError("my_skill")).not.toBeNull();
    expect(newSkillNameError("-leading")).not.toBeNull();
    expect(newSkillNameError("nested/name")).not.toBeNull();
    expect(newSkillNameError("..")).not.toBeNull();
  });

  it("asks for a name rather than complaining about an empty one", () => {
    expect(newSkillNameError("")).toBe("Give the skill a name.");
  });
});

describe("skillCommand", () => {
  it("shows the command the name will answer to", () => {
    expect(skillCommand("my-skill")).toBe("/my-skill");
  });
});

describe("newSkillTemplate", () => {
  it("seeds the frontmatter Claude Code reads", () => {
    const text = newSkillTemplate("my-skill", "Use when planning a release.");
    expect(text.startsWith("---\n")).toBe(true);
    expect(text).toContain("name: my-skill");
    expect(text).toContain("description: Use when planning a release.");
    expect(text).toContain("# my-skill");
  });

  it("still writes a description when none was given", () => {
    const text = newSkillTemplate("my-skill", "   ");
    expect(text).toMatch(/description: .+/);
  });
});

describe("pathIsTaken", () => {
  const file = (path: string, section: ConfigSection): ConfigDirFile =>
    configDirFile(path, { section, size_bytes: 10 });
  const bag = [
    file("CLAUDE.md", "claude"),
    file("settings.json", "claude"),
    file("AGENTS.md", "pi"),
    file("skills/mine/SKILL.md", "shared"),
  ];

  it("spots a path that section already holds", () => {
    expect(pathIsTaken("CLAUDE.md", "claude", bag)).toBe(true);
    expect(pathIsTaken("  CLAUDE.md ", "claude", bag)).toBe(true);
    expect(pathIsTaken("AGENTS.md", "pi", bag)).toBe(true);
  });

  it("leaves the same path free in every other section", () => {
    expect(pathIsTaken("CLAUDE.md", "shared", bag)).toBe(false);
    expect(pathIsTaken("CLAUDE.md", "pi", bag)).toBe(false);
    expect(pathIsTaken("settings.json", "pi", bag)).toBe(false);
    expect(pathIsTaken("AGENTS.md", "claude", bag)).toBe(false);
    expect(pathIsTaken("skills/mine/SKILL.md", "claude", bag)).toBe(false);
  });

  it("does not mistake a prefix for the path itself", () => {
    expect(pathIsTaken("skills/mine", "shared", bag)).toBe(false);
  });
});

describe("skillNameOfFolder", () => {
  it("names the skill a folder directly under skills/ would be", () => {
    expect(skillNameOfFolder("skills/my-skill")).toBe("my-skill");
    expect(skillNameOfFolder("skills/my-skill/")).toBe("my-skill");
  });

  it("is nothing for any other folder, however it is named", () => {
    expect(skillNameOfFolder("hooks")).toBeNull();
    expect(skillNameOfFolder("skills")).toBeNull();
    expect(skillNameOfFolder("skills/a/deeper")).toBeNull();
    expect(skillNameOfFolder("notes/skills/a")).toBeNull();
  });
});

describe("folderFirstFilePath", () => {
  it("gives a skill folder its SKILL.md, whatever first file was typed", () => {
    expect(folderFirstFilePath("skills/my-skill", "notes.md")).toBe(
      "skills/my-skill/SKILL.md",
    );
  });

  it("joins a plain folder with the first file the user named", () => {
    expect(folderFirstFilePath("hooks", "on-start.sh")).toBe("hooks/on-start.sh");
    expect(folderFirstFilePath("hooks/", " on-start.sh ")).toBe("hooks/on-start.sh");
  });
});

describe("folderFirstFileError", () => {
  it("accepts a plain name", () => {
    expect(folderFirstFileError("notes.md")).toBeNull();
  });

  it("refuses emptiness, separators and non-names", () => {
    expect(folderFirstFileError("")).not.toBeNull();
    expect(folderFirstFileError("sub/notes.md")).not.toBeNull();
    expect(folderFirstFileError("..")).not.toBeNull();
  });
});

describe("createVerdict", () => {
  const BAG = [configDirFile("settings.json", { section: "claude" })];

  it("says nothing about fields not yet filled in, and is not ready", () => {
    const verdict = createVerdict(
      { mode: "file", name: "", firstFile: "" },
      "shared",
      BAG,
      MACHINE_LOCAL,
    );
    expect(verdict.problem).toBeNull();
    expect(verdict.ready).toBe(false);
  });

  it("is ready exactly when nothing is wrong", () => {
    const verdict = createVerdict(
      { mode: "file", name: "NOTES.md", firstFile: "" },
      "shared",
      BAG,
      MACHINE_LOCAL,
    );
    expect(verdict).toMatchObject({ path: "NOTES.md", problem: null, ready: true });
  });

  it("judges a taken path in its own section alone", () => {
    const claude = createVerdict(
      { mode: "file", name: "settings.json", firstFile: "" },
      "claude",
      BAG,
      MACHINE_LOCAL,
    );
    expect(claude.problem).toMatch(/already in claude only/);
    expect(claude.ready).toBe(false);
    const pi = createVerdict(
      { mode: "file", name: "settings.json", firstFile: "" },
      "pi",
      BAG,
      MACHINE_LOCAL,
    );
    expect(pi.ready).toBe(true);
  });

  it("waits for a plain folder's first file, and blames the right field", () => {
    const waiting = createVerdict(
      { mode: "folder", name: "hooks", firstFile: "" },
      "shared",
      BAG,
      MACHINE_LOCAL,
    );
    expect(waiting).toMatchObject({ asksFirstFile: true, problem: null, ready: false });
    const smuggled = createVerdict(
      { mode: "folder", name: "hooks", firstFile: "sub/on-start.sh" },
      "shared",
      BAG,
      MACHINE_LOCAL,
    );
    expect(smuggled.firstFileProblem).toBe(true);
    expect(smuggled.ready).toBe(false);
  });

  it("turns a skills/ folder into its seeded SKILL.md path", () => {
    const verdict = createVerdict(
      { mode: "folder", name: "skills/my-skill", firstFile: "" },
      "shared",
      BAG,
      MACHINE_LOCAL,
    );
    expect(verdict).toMatchObject({
      path: "skills/my-skill/SKILL.md",
      skillName: "my-skill",
      asksFirstFile: false,
      ready: true,
    });
  });
});

describe("the path length cap", () => {
  it("is the server's configpath.MaxPathLength, so the form refuses what the store would", () => {
    const serverCap = /^\s*MaxPathLength\s*=\s*(\d+)$/m.exec(serverConfigPaths);
    const cap = Number(serverCap?.[1]);
    expect(pathError("x".repeat(cap))).toBeNull();
    expect(pathError("x".repeat(cap + 1))).not.toBeNull();
  });
});
