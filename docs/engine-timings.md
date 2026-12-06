# Engine timings

Timings of the speech engines, measured with the tests in **Admin →
Settings** (D96, NFR-PERF-05). Measure again with the same texts when the
machine, an engine or a model changes, and add a section.

The goals (07, NFR-PERF):

- **NFR-PERF-02**: an attempt of up to 10 s of speech is scored within 10 s.
- **NFR-PERF-03**: one segment's speech is ready within 30 s.

## Texts

Generate each text with the voice test, save the audio from the player, and
upload it to the speech-to-text test.

- **Short** (44 characters):
  `The quick brown fox jumps over the lazy dog.`
- **Long** (237 characters; for the voice test, raise "Segment text max
  length" to 300 first, then set it back):
  `Every morning, Anna walks her dog along the river before school. Today it was raining, so she took an umbrella, but the wind turned it inside out twice. By the time they reached the old bridge, both of them were soaking wet and laughing.`

Avoid repeating a sentence to make a longer text: whisper takes repeated
text for a loop and may return it only once.

## 2026-12-06, test build v0.0.1-t12.1

- Machine: Intel N100, in an LXC container (CT) on Proxmox, with 4 CPUs
  and 8 GB of RAM.
- Speech-to-text: whisper.cpp server, image
  `ghcr.io/ggml-org/whisper.cpp:main` of 2026-12-06, model `small.en`.
- Voices: Kokoro-FastAPI, image `ghcr.io/remsky/kokoro-fastapi-cpu:v0.10.0`,
  model `kokoro`.

| Text | Voice: audio | Voice: time | STT: audio | STT: time | Transcript |
|------|--------------|-------------|------------|-----------|------------|
| Short | 2.9 s | 2.3 s | 3.0 s | 8.8 s | Right |
| Not recorded | 11.0 s | 8.0 s | 11.0 s | 8.8 s | Only the fox sentence: probably a repeated text |
| Long | 12.4 s | 8.8 s | 12.4 s | 9.9 s | Right, without commas |

- Speech-to-text costs about 8.5 s per call whatever the length, up to 30 s
  of audio (whisper's window), plus a little per word. A 10 s attempt takes
  about 9.5 s: NFR-PERF-02 is met, with little margin.
- Voices take less time than the audio lasts: NFR-PERF-03 is met with a
  wide margin.

Not measured yet:

- two transcriptions at once (two browser tabs), against D73;
- `small.en-q5_1`, a quantized `small.en`, with the long text.
