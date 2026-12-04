# Fixture repo

A stand-in for an upstream skills repo, laid out so that every discovery rule
is readable as a directory listing rather than only as an assertion:

| Path                                             | Why it is here                        |
| ------------------------------------------------ | ------------------------------------- |
| `SKILL.md`                                        | a skill at the repository root        |
| `skills/engineering/{tdd,tdd-course,research}/`   | the ordinary catalog layout           |
| `skills/productivity/deep/grilling/`              | exactly on the depth bound            |
| `skills/productivity/deep/deeper/over-deep/`      | one segment past it: never offered   |
| `skills/.curated/reviewing/`                      | a curated discovery root              |
| `skills/engineering/internal-audit/`              | marked internal: never offered       |
| `skills/engineering/Data_Science/`                | a name that is no `/command`: offered, disabled |
| `.agents/skills/planning/`                        | an agent-specific discovery root      |
| `.claude-plugin/plugin.json`                      | a manifest declaring a skill by path  |
| `plugins/release/skills/shipping/`                | reachable only through that manifest  |
| `examples/demo/`                                  | outside every root: never offered    |

Only picked skill directories are ever imported; `README.md`, `LICENSE` and
`docs/` exist so the importer has something to leave behind.
