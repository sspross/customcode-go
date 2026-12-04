# Domain docs

Single-context: one `GLOSSARY.md` and one `docs/adr/` at the repository root, plus the spec in `docs/spec.md`.

## Before working in an area

- Read `GLOSSARY.md` once it exists. Until then the domain terms (Machine, Outpost, Project, Session, Terminal, Harness, Config Dir, Rucksack, Agent State) are used as `docs/spec.md` uses them.
- Read the ADRs in `docs/adr/` that touch the area.
- Read the section of `docs/spec.md` the ticket names.

## Use the vocabulary

Name a domain concept by its glossary term everywhere: issue titles, package and type names, test names, docs. A concept with no term yet is either language the project does not use, or a gap to record in `GLOSSARY.md`.

## ADR conflicts

Work that contradicts an ADR says so explicitly, naming the ADR and why it is worth reopening. A new decision with a rejected alternative becomes a new ADR in `docs/adr/`, numbered after the last one.
