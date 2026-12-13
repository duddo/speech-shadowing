// The author's own recording of a segment, in the exercise editor
// (FR-AUT-11, S11): record in the browser up to the limit, play the take
// back, then keep it (upload) or discard it.
//
// Each segment that can be recorded has a .recorder: a Record button
// (data-start) and an empty panel. Its data-action is where a kept take
// goes; data-max, the limit in seconds. The texts come from
// #recorder-texts, in the page's language.
//
// Recording needs JavaScript and a browser that can record (D83): the
// recorders stay hidden until this script shows them.
//
// The server answers a kept take with the segment as it is now. It takes
// the segment's place through htmx, so that its htmx attributes work.
//
// This file is a module (type="module" in the page): its names stay in it.

const lang = document.documentElement.lang;

if (canRecord()) {
  showRecorders(document);
  // htmx puts new pieces in the page, e.g. a segment just added: show
  // their recorders too.
  document.addEventListener("htmx:load", function (event) {
    showRecorders(event.detail.elt);
  });
  document.addEventListener("click", onClick);
}

function canRecord() {
  return Boolean(window.MediaRecorder && navigator.mediaDevices && navigator.mediaDevices.getUserMedia);
}

function showRecorders(root) {
  for (const box of root.querySelectorAll(".recorder[hidden]")) {
    box.hidden = false;
  }
}

function onClick(event) {
  const start = event.target.closest(".recorder [data-start]");
  if (start) {
    record(start.closest(".recorder"));
  }
}

// texts returns the recorder's texts, from #recorder-texts: stop, keep,
// discard, elapsed, sending, denied, failed.
function texts() {
  return document.getElementById("recorder-texts").dataset;
}

// record records a take in the recorder box: the elapsed time and Stop
// while recording, then the take to review.
async function record(box) {
  let stream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({audio: true});
  } catch {
    reset(box, texts().denied);
    return;
  }

  // Reference audio playing on the page would end up in the take.
  for (const audio of document.querySelectorAll("audio")) {
    audio.pause();
  }

  const chunks = []; // the recording, in the pieces the recorder gives
  const recorder = new MediaRecorder(stream);
  recorder.addEventListener("dataavailable", function (event) {
    chunks.push(event.data);
  });

  function stop() {
    if (recorder.state === "recording") {
      recorder.stop();
    }
  }

  const max = Number(box.dataset.max);
  const started = performance.now();
  const elapsed = document.createElement("p");
  elapsed.setAttribute("aria-live", "off"); // read out on demand, not every 200 ms
  function showElapsed() {
    const seconds = (performance.now() - started) / 1000;
    elapsed.textContent = texts().elapsed
      .replace("{elapsed}", seconds.toLocaleString(lang, {minimumFractionDigits: 1, maximumFractionDigits: 1}))
      .replace("{max}", max);
  }
  showElapsed();
  const elapsedTimer = setInterval(showElapsed, 200);
  const limitTimer = setTimeout(stop, max * 1000);

  box.querySelector("[data-start]").hidden = true;
  box.querySelector(".recorder-panel").replaceChildren(elapsed, makeButton(texts().stop, stop));

  recorder.addEventListener("stop", function () {
    clearInterval(elapsedTimer);
    clearTimeout(limitTimer);
    for (const track of stream.getTracks()) {
      track.stop(); // the browser stops showing the microphone in use
    }
    review(box, new Blob(chunks, {type: recorder.mimeType}));
  });
  recorder.start();
}

// review shows a take to play back, with Keep and Discard.
function review(box, take) {
  const url = URL.createObjectURL(take); // the address the <audio> plays it from
  const player = document.createElement("audio");
  player.controls = true;
  player.src = url;

  const keep = makeButton(texts().keep, function () {
    upload(box, take, url, [keep, discard]);
  });
  const discard = makeButton(texts().discard, function () {
    URL.revokeObjectURL(url);
    reset(box);
  });
  box.querySelector(".recorder-panel").replaceChildren(player, keep, discard);
}

// upload sends a kept take. The reply, also when the server refuses the
// take (400, 409, 422), is the segment as it is now: it replaces the
// segment on the page. With no reply, the take stays, to try again.
async function upload(box, take, url, buttons) {
  for (const button of buttons) {
    button.disabled = true;
  }
  const panel = box.querySelector(".recorder-panel");
  const sending = document.createElement("p");
  sending.setAttribute("aria-busy", "true");
  sending.textContent = texts().sending;
  panel.append(sending);

  const form = new FormData();
  form.append("audio", take, "recording");
  try {
    const response = await fetch(box.dataset.action, {method: "POST", body: form, headers: {"HX-Request": "true"}});
    const segment = response.ok || response.status === 400 || response.status === 409 || response.status === 422;
    if (!segment) {
      throw new Error("status " + response.status);
    }
    const html = await response.text();
    URL.revokeObjectURL(url);
    htmx.swap(box.closest(".segment"), html, {swapStyle: "outerHTML"});
  } catch {
    sending.remove();
    for (const button of buttons) {
      button.disabled = false;
    }
    panel.append(alertParagraph(texts().failed));
  }
}

// reset puts a recorder back to its Record button, with a message if one
// is given.
function reset(box, message) {
  const panel = box.querySelector(".recorder-panel");
  panel.replaceChildren();
  if (message) {
    panel.append(alertParagraph(message));
  }
  box.querySelector("[data-start]").hidden = false;
}

function makeButton(text, onClick) {
  const button = document.createElement("button");
  button.type = "button";
  button.textContent = text;
  button.addEventListener("click", onClick);
  return button;
}

function alertParagraph(text) {
  const p = document.createElement("p");
  p.setAttribute("role", "alert");
  p.textContent = text;
  return p;
}
