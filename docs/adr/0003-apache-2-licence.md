---
status: accepted
---

# Publish everything under Apache-2.0

customcode is to be open source, used by single developers on their own servers, with no hosted service behind it. We decided to publish it under Apache-2.0, as one licence for everything: the server, the Outpost, the deploy-owned skills and instruction files, and the docs. The copyright line in `NOTICE` is `Copyright 2026 The customcode authors` and carries no personal name. This is a project decision, not legal advice.

## Considered Options

- **FSL or BSL.** Rejected: neither is open source by the OSI definition, and the goal says open source.
- **AGPL-3.0.** Rejected: there is no hosted service to protect, it changes nothing for a single developer on their own server, and it deters some users and employers.
- **MIT.** Rejected in favour of Apache-2.0, which adds an explicit patent grant, puts a contribution under the same licence through its section 5 without a separate agreement, and grants no trademark rights, so the name stays with the project. The accepted cost is a longer text and a `NOTICE` file to maintain.
- **A separate licence for the docs.** Rejected: one licence covers everything.
- **A contributor licence agreement.** Rejected: outside pull requests come in under Apache-2.0 section 5.

## Consequences

- A third party may build a closed product or a hosted service on customcode. Accepted as the cost of a permissive licence.
- The maintainer's ability to relicense alone ends with the first merged outside pull request. Accepted.
- The Go binaries link statically, so a dependency must be under MIT, BSD, Apache-2.0, ISC or MPL-2.0. GPL, LGPL and AGPL dependencies are refused. A CI check enforces the rule.
- A third-party notices file is generated for every release and shipped with it, beside the SBOM.
