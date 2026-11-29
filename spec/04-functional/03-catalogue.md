# 04.03 — Catalogue (CAT)

Status: draft

Covers journey L2. Items marked *(proposal)* are not decided yet.

- **FR-CAT-01**: The catalogue lists published exercises only, newest published
  first.
- **FR-CAT-02**: Layout: a list, not a carousel. *(proposal: a list works
  better on phones and with search)*
- **FR-CAT-03**: Each entry shows title, description, number of segments and,
  if the learner has practised it, their exercise score.
- **FR-CAT-04**: Exercise score = the mean of the learner's best score on each
  segment, with unattempted segments counting 0. Shown as a percentage with
  the D37 colours, plus "k / N attempted". *(proposal)*
- **FR-CAT-05**: A search box filters the list by title and description.
  Matching ignores case and accents and matches substrings.
- **FR-CAT-06**: With no exercises, or no search matches, a short message is
  shown.
- **FR-CAT-07**: No pagination in v1. *(proposal: at the expected scale, tens
  of exercises, D13)*
