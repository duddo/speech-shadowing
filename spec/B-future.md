# Appendix B — Future expansions

Status: done

Features discussed and left out of v1 (D51), with the decision that deferred
them. v1 should not make them harder to add later.

| Feature | Notes | Deferred by |
|---------|-------|-------------|
| Other target languages | Language is already data (Language entity, language-specific normalisation); STT already receives the exercise's language (D126). Needs a language choice in the exercise form. | D2 |
| Pronunciation and prosody scoring | Phonemes, rhythm, intonation vs the reference audio. The scorer is behind an interface (FR-SCO-04). | D6 |
| Speak-along shadowing | Speak while the reference plays; needs headphones. | D23 |
| Class features | Classes, assignments, teacher view of student progress. | D7 |
| Global leaderboard | Nicknames are already unique for this (D44). Must respect D9 (no push to competition). | D10 |
| Progress across devices | E.g. a recovery code to restore a learner on another browser. | D11 |
| Translations and notes on segments | E.g. an Italian translation, pronunciation tips. | D17 |
| Levels and tags | E.g. A1–B1, "easy" / "advanced", topics; filters in the catalogue. | D17 |
| Paste and split | The author pastes a whole text; the app splits it into segments by sentence for review. | D51 |
| Audio file upload for authors | Excluded for copyright concerns; would need a policy and checks. | D19 |
| Exercise versioning | Link scores to the version of a segment they were earned on. | D18 |
| Hide reference text | Listening-only practice. | D31 |
| Jump to any segment | Free navigation instead of previous/next. | D24 |
| Resume an exercise | Pick up where the learner left off: on the exercise page, next to "Start exercise", a "Resume from sentence N" button that opens the sentence after the last one attempted. The stored attempts already tell which sentences were practised (FR-PRG), so no new data is needed. | — |
| Third-party sign-in | E.g. Google. Rejected for now to avoid lock-in. | D12 |
| Stricter magic link | B: the link signs in only the browser that requested it. C: the link approves the waiting browser from any device (needs polling and a matching code). | D54 |
| More than one admin | Grant and revoke the admin role. | D56 |
| Robot voice | A deliberately robotic, old-style voice, a nod to "Fitter Happier" (1997), e.g. eSpeak NG behind an OpenAI-compatible wrapper. | D47 |
| Lossless reference audio | Keep a FLAC copy next to the MP3, for speak-along and timing-based scoring; higher quality in general. | D72 |
| Usage statistics | Record requests to build dashboards: usage, most practised exercises, etc. Privacy: request logs with IPs or learner IDs are personal data; prefer aggregated, anonymous counters. | — |
| Learner time zones | Show dates in each learner's own time zone instead of Europe/Rome. | D131 |
| Colour-blind-friendly colours | Score and word-diff colours chosen for colour-blind users. | D37 |
| Avatar images | A picture for each learner. Must stay safe for minors (no free uploads, or moderation). | — |
| Images for exercises and segments | Uploaded by authors. Copyright and moderation concerns, as for audio (D19). | — |
| Automated browser tests | E.g. Playwright on Chrome, Firefox and WebKit, with a simulated microphone. | D98 |
| BSD support | FreeBSD/OpenBSD builds, an rc.d service script, and install-script support (ffmpeg from ports/pkg). | D102 |
| More engine adapters | Protocols other than the OpenAI-compatible API, e.g. Kyutai TTS. | D63 |
| GPU engines | Larger models (e.g. Kyutai TTS) on a GPU host. | D67 |
| TTS on several servers | A voice served by more than one TTS server, with the jobs shared among them, e.g. to the one with a free slot; a server that fails is skipped until it answers again. Today each voice has one endpoint, and TTS jobs run one at a time (D117). | D117 |
| Reassign exercises | The admin assigns an exercise to another author, revoked ones included. | D55 |
| Formatted emails | HTML emails with colours and formatting, keeping the plain-text version as the alternative part. | D159 |
| Errors in the admin panel | The admin panel shows recent errors worth acting on, e.g. emails that failed to send (D172), so the admin needn't read the server logs. Same rules as the logs: no IP addresses, nicknames or emails (D93). | D172 |
| Log analyser | A small command-line tool with a text interface (TUI), run on the server, to look back over the app's logs for a chosen period: errors and warnings grouped and counted, requests by route and status, the durations of transcriptions and TTS jobs as averages and slowest cases (NFR-PERF-05), trends day by day. Following new lines as they come is secondary. The logs already hold no personal data (D93). | — |
| Donations | A plain link to Ko-fi or a similar service, on the About page or in the footer, aimed at adults (parents, teachers). No third-party widget or script (NFR-PRIV-03, NFR-SEC-05); no prompts in the practice flow (D9). Tax treatment still open (O4). | D150 |
| MCP server for exercise creation | An author creates and edits their exercises from an AI assistant through the Model Context Protocol: create an exercise, add segments, publish. Needs a token per author and the same ownership checks as the editor (D20). | — |
