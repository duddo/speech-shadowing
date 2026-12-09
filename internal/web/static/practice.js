// The recording area of the practice page (S3, FR-PRA-06…16): record a
// take, send it, show the result.
//
// The area, #take, shows one state at a time: "ready", "recording",
// "scoring", the result, "too short"… Each state is a piece of HTML made by
// the server (practice.html). The server's reply to a take is one; the
// page holds the others in <template id="take-…"> elements, which
// showState copies into the area. Each state has data-announce: what the
// status region reads out to screen readers (NFR-ACC-04).
//
// #take's data attributes: data-action, where takes go; data-max and
// data-min, a take's longest and shortest, in seconds; data-silence, the
// silence threshold, in dBFS; data-elapsed, the text of the elapsed time.
//
// This file is a module (type="module" in the page): its names stay in it.

const area = document.getElementById("take");
const status = document.getElementById("take-status");
const lang = document.documentElement.lang;

// What the area is doing: "idle", "recording" or "scoring". A new take
// starts only when idle (FR-PRA-11).
let phase = "idle";

// The last take sent, {blob, url}: Retry sends it again (D144), and the
// result plays it back (FR-PRA-13). url is the address the page's <audio>
// plays it from.
let take = null;

// While recording: the browser's recorder, when it started, and the
// timers of the elapsed time and of the limit.
let recorder = null;
let recordingStarted = 0;
let elapsedTimer = 0;
let limitTimer = 0;

// Whether the learner works the area with the keyboard: then the focus
// follows the states, so that they can go on (NFR-ACC-02).
let usingKeyboard = false;

if (area) {
  area.addEventListener("click", onClick);
  window.addEventListener("pagehide", forgetTake);
  if (!canRecord()) {
    showState("unsupported");
  }
}

// onClick handles the buttons of every state: they all live in the area.
function onClick(event) {
  // A click made with the keyboard (Enter, Space) has no mouse clicks.
  usingKeyboard = event.detail === 0;
  if (event.target.closest("[data-record]")) {
    startRecording();
  } else if (event.target.closest("[data-stop]")) {
    stopRecording();
  } else if (event.target.closest("[data-retry]")) {
    if (phase === "idle" && take) {
      send();
    }
  }
}

function canRecord() {
  return Boolean(window.MediaRecorder && navigator.mediaDevices && navigator.mediaDevices.getUserMedia);
}

// ---- Recording --------------------------------------------------------

async function startRecording() {
  if (phase !== "idle") {
    return;
  }
  phase = "recording";
  prepareMeter(); // now, during the click: see prepareMeter

  // The browser asks for the microphone the first time (FR-PRA-07).
  let stream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({audio: true});
  } catch (error) {
    stopMeter();
    phase = "idle";
    // Refused now or before: browsers don't ask again (D137). The state
    // names stay literal: a test checks each has its template.
    if (error.name === "NotFoundError" || error.name === "OverconstrainedError") {
      showState("no-mic");
    } else {
      showState("blocked");
    }
    return;
  }

  // The reference audio must not play into the take (FR-PRA-06).
  for (const audio of document.querySelectorAll("audio")) {
    audio.pause();
  }

  startMeter(stream);
  const chunks = []; // the recording, in the pieces the recorder gives
  const rec = new MediaRecorder(stream);
  rec.addEventListener("dataavailable", function (event) {
    chunks.push(event.data);
  });
  rec.addEventListener("stop", function () {
    recorded(stream, new Blob(chunks, {type: rec.mimeType}));
  });
  recorder = rec;
  recorder.start();
  recordingStarted = performance.now();

  showState("recording");
  showElapsed();
  elapsedTimer = setInterval(showElapsed, 200);
  limitTimer = setTimeout(stopRecording, maxSeconds() * 1000); // FR-PRA-08
}

// stopRecording stops the recorder: the Stop button, or the limit. The
// recorder then calls recorded.
function stopRecording() {
  if (recorder && recorder.state === "recording") {
    recorder.stop();
  }
}

// recorded runs when a recording stops. It sends the take, unless it is
// too short, or has too little sound (FR-PRA-09, 10).
function recorded(stream, blob) {
  clearInterval(elapsedTimer);
  clearTimeout(limitTimer);
  for (const track of stream.getTracks()) {
    track.stop(); // the browser stops showing the microphone in use
  }
  const littleSound = tooLittleSound();
  stopMeter();
  recorder = null;

  const seconds = (performance.now() - recordingStarted) / 1000;
  if (seconds < minSeconds() || littleSound || blob.size === 0) {
    phase = "idle";
    showState("short");
    return;
  }
  forgetTake();
  take = {blob: blob, url: URL.createObjectURL(blob)};
  send();
}

// showElapsed shows the elapsed time and the limit, e.g. "3.2 / 15 s".
function showElapsed() {
  const seconds = (performance.now() - recordingStarted) / 1000;
  const text = area.dataset.elapsed
    .replace("{elapsed}", seconds.toLocaleString(lang, {minimumFractionDigits: 1, maximumFractionDigits: 1}))
    .replace("{max}", maxSeconds().toLocaleString(lang, {maximumFractionDigits: 1}));
  area.querySelector("[data-elapsed-time]").textContent = text;
}

function maxSeconds() {
  return Number(area.dataset.max);
}

function minSeconds() {
  return Number(area.dataset.min);
}

// forgetTake frees the last take. It lives only while the learner is on
// this page (FR-PRA-13).
function forgetTake() {
  if (take) {
    URL.revokeObjectURL(take.url);
    take = null;
  }
}

// ---- Measuring a take's sound -----------------------------------------
// The browser refuses a take with too little sound, measured as the
// server does (D132): the time from its first moment above the silence
// threshold to its last. A silent take has none, a click alone almost
// none. While recording, the microphone's sound is read every 40 ms.

const readingEvery = 40; // ms
let meterContext = null; // the browser's audio processing
let meterTimer = 0;
let firstLoud = null; // when the first and the last loud readings came
let lastLoud = null;

// prepareMeter makes the audio processing. It must run during the click:
// browsers start it only on a user's action.
function prepareMeter() {
  meterContext = new AudioContext();
  firstLoud = null;
  lastLoud = null;
}

// startMeter reads the microphone's sound every readingEvery ms, and notes
// the readings with a sample above the silence threshold.
function startMeter(stream) {
  const analyser = meterContext.createAnalyser();
  analyser.fftSize = 2048; // samples a reading: about 40 ms
  meterContext.createMediaStreamSource(stream).connect(analyser);
  const samples = new Float32Array(analyser.fftSize);
  const threshold = Math.pow(10, Number(area.dataset.silence) / 20); // from dBFS to a sample's value

  meterTimer = setInterval(function () {
    analyser.getFloatTimeDomainData(samples);
    if (isLoud(samples, threshold)) {
      if (firstLoud === null) {
        firstLoud = performance.now();
      }
      lastLoud = performance.now();
    }
  }, readingEvery);
}

function isLoud(samples, threshold) {
  for (const sample of samples) {
    if (Math.abs(sample) >= threshold) {
      return true;
    }
  }
  return false;
}

// tooLittleSound reports whether the take had less sound than the
// shortest take allowed. If the audio processing never ran, it can't
// tell: it says no, and the server decides.
function tooLittleSound() {
  if (meterContext.state !== "running") {
    return false;
  }
  if (firstLoud === null) {
    return true;
  }
  const seconds = (lastLoud - firstLoud + readingEvery) / 1000;
  return seconds < minSeconds();
}

function stopMeter() {
  clearInterval(meterTimer);
  meterContext.close();
}

// ---- Scoring and states -----------------------------------------------

// send sends the take and shows the server's reply: the result (200), "too
// short" or "nothing recognised" (422), "busy" (503). Any other reply, or
// none, shows the error state, whose Retry sends the same take again
// (FR-PRA-16, D144).
async function send() {
  phase = "scoring";
  showState("scoring");
  const form = new FormData();
  form.append("audio", take.blob, "recording");
  try {
    const response = await fetch(area.dataset.action, {method: "POST", body: form});
    if (response.status === 200 || response.status === 422 || response.status === 503) {
      showReply(await response.text());
    } else {
      showState("error");
    }
  } catch {
    showState("error"); // no reply, e.g. the network is down
  }
  phase = "idle";
}

// showReply shows a state the server sent. A result gets the learner's own
// take, to play back (FR-PRA-13).
function showReply(html) {
  const reply = document.createElement("template");
  reply.innerHTML = html;
  const own = reply.content.querySelector("[data-own]");
  if (own) {
    const audio = document.createElement("audio");
    audio.controls = true;
    audio.src = take.url;
    own.append(audio);
    own.hidden = false;
  }
  show(reply.content);
}

// showState shows one of the states the page holds: <template
// id="take-name">.
function showState(name) {
  const template = document.getElementById("take-" + name);
  show(template.content.cloneNode(true));
}

// show puts a state in the area and announces it. For keyboard users, the
// focus moves to its first button or link.
function show(content) {
  area.replaceChildren(content);
  const state = area.querySelector("[data-announce]");
  if (state) {
    status.textContent = state.dataset.announce;
  } else {
    status.textContent = "";
  }
  const first = area.querySelector("button, a");
  if (usingKeyboard && first) {
    first.focus();
  }
}
