# Engine timings

Timings of the speech engines, measured with the tests in **Admin →
Settings** (D96, NFR-PERF-05). Measure again with the same texts when the
machine, an engine or a model changes, and add rows to the table.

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

## Machines and engines

- **N100**: Intel N100, in an LXC container (CT) on Proxmox, with 4 CPUs
  and 8 GB of RAM.
- **i7**: Intel Core i7-4710HQ (4 cores, 8 threads), bare metal, with
  16 GB of RAM. Its GPU, a GeForce GTX 850M, is unused: the engine images
  run on the CPU.

Both run the engines of `deploy/engines/compose.yaml`:

- Speech-to-text: whisper.cpp server, image
  `ghcr.io/ggml-org/whisper.cpp:main` (a daily build; on the N100, that of
  2026-12-06), model `small.en`.
- Voices: Kokoro-FastAPI, image `ghcr.io/remsky/kokoro-fastapi-cpu:v0.10.0`,
  model `kokoro`.

## Timings

Measured on 2026-12-06 with test build v0.0.1-t12.1, one run each: a
single run can be off, e.g. the i7 took longer than the N100 for the short
text's voice.

| Machine | Text | Voice: audio | Voice: time | STT: audio | STT: time | Transcript |
|---------|------|--------------|-------------|------------|-----------|------------|
| N100 | Short | 2.9 s | 2.3 s | 3.0 s | 8.8 s | Right |
| N100 | Long | 12.4 s | 8.8 s | 12.4 s | 9.9 s | Right, without commas |
| i7 | Short | 2.9 s | 3.2 s | 3.0 s | 4.3 s | Right |
| i7 | Long | 12.4 s | 6.5 s | 12.4 s | 5.3 s | Right, without commas |

- Speech-to-text costs about the same per call whatever the length, up to
  30 s of audio (whisper's window), plus a little per word: about 8.5 s on
  the N100, 4 s on the i7. A 10 s attempt takes about 9.5 s on the N100:
  NFR-PERF-02 is met, with little margin. On the i7 it takes about 5 s.
- Voices take about as long as the audio lasts, or less: NFR-PERF-03 is met
  with a wide margin on both machines.

Not measured yet:

- two transcriptions at once (two browser tabs), against D73;
- `small.en-q5_1`, a quantized `small.en`, with the long text.
