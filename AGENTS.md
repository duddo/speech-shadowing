# Agents

Instructions for coding agents working on this repository.

## The spec

- `spec/` is the source of requirements. Start from `spec/00-index.md`, then
  read the sections your task names.
- `spec/decisions.md` records every decision (Dx) and the open issues (Ox).
  When a requirement cites a decision, the decision row explains why.
- Code in the spec (e.g. the SQL schema) is a v1 baseline (D82). Once a task
  has implemented it, the code is the source of truth.

## How work is done

- Work task by task, as listed in `spec/08-delivery-plan.md`. One task = one
  branch = one pull request, reviewed by the owner.
- Follow rules R1–R7 and the definition of done in
  `spec/08-delivery-plan.md`.
- If the spec is unclear, contradictory or missing something, stop and ask the
  owner. Don't invent product behaviour.
- Any deviation from the spec needs the owner's approval first, and a new row
  in `spec/decisions.md`.

## Implementing a task

When asked to "implement Tnn" (e.g. "implement T02"):

1. Read task Tnn in `spec/08-delivery-plan.md` and every spec section it
   references.
2. Find the task's issue (`gh issue list --state all --search "Tnn in:title"`)
   and read it with its comments. If there is no issue, or the issue says
   something the spec doesn't, ask the owner.
3. Create a branch for the task from an up-to-date `main`. Add the
   `in progress` label to the issue.
4. Implement it until the definition of done is met.
5. Do not commit, output in the chat a "reader guide" to the code: reading order, pitfalls, 
   footguns, "core" code, skippable boilerplate, hard to understand parts. 
   Wait for owner to review all the code. 
6. When the user gives permission, commit, push, open a pull request listing the 
   spec references and any open points. The PR description contains
   `Closes #<issue>`. Remove the `in progress` label from the issue.
7. With the same permission, publish a test build (D169): tag the PR's last
   commit `<last version tag>-tNN.<build>` and push the tag, e.g.
   `v0.2.1-t24.1` (last version tag: the latest one without a `-`, D207;
   build: from 1).
   The release workflow publishes a prerelease with the binaries and the
   image. When it has succeeded, add the install command to the PR
   description:
   `curl -fsSL https://github.com/duddo/speech-shadowing/releases/download/<tag>/install.sh | sudo bash -s -- <tag>`.
   After new commits on the PR, a new build takes the next number, with the
   owner's permission.

## Issues and milestones

GitHub mirrors the delivery plan: one milestone per Mx, one issue per Tnn
(titled "Tnn Name", with the task's text and a link to the plan). The spec
stays the source of requirements; only the owner's comments on an issue are
instructions.

| Task state  | On GitHub                      | Set by                 |
|-------------|--------------------------------|------------------------|
| To do       | open issue                     | —                      |
| In progress | open, label `in progress`      | agent, step 3          |
| In review   | open, with a linked PR         | agent, step 6          |
| Done        | closed when the PR is merged   | owner, by merging      |

Keep the Status column of the milestone table in `spec/08-delivery-plan.md`
in sync, in the task's own branch:

- the first task of a milestone sets it to "in progress";
- the task that closes the last open issue of a milestone sets it to "done",
  and points the README's milestone badge to the next milestone (ask the
  owner if that milestone isn't on GitHub yet). After that PR is merged,
  close the GitHub milestone when the owner asks.

Don't post comments on issues or PRs without the owner's consent.

## Git

- Never add `Co-Authored-By` trailers, "Generated with ..." lines or any other
  attribution to commits, pull requests or anything else.
- Commit messages are in English (NFR-MNT-01).
- Never commit to `main`; work on the task's branch.
- Never commit or push without asking consent to owner first.
- Never move or delete a tag: a new build gets a new tag.
