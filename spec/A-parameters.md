# Appendix A — Configurable parameters

Status: done

Every limit and threshold in the spec is configurable (D50) from the admin
settings panel (D65). The value below is the default.

| Parameter | Default | Source |
|-----------|---------|--------|
| Learner recording: max length | 3× reference audio length | D33, FR-PRA-08 |
| Learner recording: floor of the max length | 5 s | D133, FR-PRA-08 |
| Learner recording: min length | 0.5 s | FR-PRA-09 |
| Slow playback speed | 0.75× | D32, FR-PRA-05 |
| Score colour thresholds | red ≤ 33 %, yellow ≤ 66 %, green above | D37, FR-SCO-09 |
| Learner inactivity before deletion | 12 months | D42, FR-LRN-11 |
| Learner cookie lifetime | 12 months, renewed on each visit | FR-LRN-04 |
| Nickname length | 3–20 characters | D44, FR-LRN-07 |
| Author/admin session lifetime | 30 days, renewed on use | D25, D141 |
| Language and theme cookies lifetime | 12 months | D141, FR-I18N-04, D184 |
| Exercise title max length | 100 characters | FR-AUT-03 |
| Exercise description max length | 500 characters | FR-AUT-03 |
| Segment text max length | 200 characters | FR-AUT-06 |
| Segments per exercise | 50 | FR-AUT-06 |
| Author recording max length | 30 s | FR-AUT-11 |
| Reference audio: silence threshold | -50 dBFS | D52, D175, FR-AUT-13 |
| Reference audio: silence kept at each end | 0.1 s | D175, FR-AUT-13 |
| Reference audio: loudness | -19 LUFS | D52, D175, FR-AUT-13 |
| Magic link validity | 15 minutes, single use | D53, FR-ACC-04 |
| Recovery link validity (`admin-login`) | 15 minutes, single use | D76, FR-ACC-20 |
| Invitation link validity | 7 days | D53, FR-ACC-11 |
| Sign-in request rate limit | 5 per hour, per email and per IP | D53, FR-ACC-05 |
| Concurrent transcriptions | 2 | D73 |
| Transcription queue timeout | 30 s | D73 |
| Concurrent TTS jobs | 1 | D117 |
| TTS automatic retries | 1 | D94, NFR-REL-02 |
| TTS status polling interval | 2 s | D85 |
| Timeout for external calls (STT, TTS, ffmpeg, SMTP) | 60 s | D118 |
| Upload size limit (recordings) | 5 MB | D94 |
