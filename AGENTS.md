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

## Git

- Never add `Co-Authored-By` trailers, "Generated with ..." lines or any other
  attribution to commits, pull requests or anything else.
- Commit messages are in English (NFR-MNT-01).
- Never commit to `main`; work on the task's branch.
