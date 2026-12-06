// The author's own recording of a segment (FR-AUT-11, S11): record in the
// browser up to the limit, play the take back, then keep it (upload) or
// discard it. Recording needs JavaScript (D83): without it, or without a
// microphone API, the "Record" button stays hidden.
//
// Each .recorder holds a start button and an empty panel; its data-action
// is where a kept take goes, data-max the limit in seconds. The texts come
// from #recorder-texts, in the page's language. The server's reply, the
// segment as it is now, takes the segment's place, through htmx so that
// its htmx attributes work.
{
  const supported = !!(window.MediaRecorder && navigator.mediaDevices && navigator.mediaDevices.getUserMedia);

  const texts = () => document.getElementById("recorder-texts").dataset;

  const show = root => {
    if (!supported) return;
    for (const box of root.querySelectorAll(".recorder[hidden]")) box.hidden = false;
  };

  const button = (text, onClick) => {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = text;
    b.addEventListener("click", onClick);
    return b;
  };

  // reset puts a recorder back to its start button.
  const reset = (box, message) => {
    const panel = box.querySelector(".recorder-panel");
    panel.replaceChildren();
    if (message) {
      const p = document.createElement("p");
      p.setAttribute("role", "alert");
      p.textContent = message;
      panel.append(p);
    }
    box.querySelector("[data-start]").hidden = false;
  };

  const seconds = s => s.toLocaleString(document.documentElement.lang, {minimumFractionDigits: 1, maximumFractionDigits: 1});

  const record = async box => {
    const t = texts();
    const max = Number(box.dataset.max);
    const start = box.querySelector("[data-start]");
    const panel = box.querySelector(".recorder-panel");
    let stream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({audio: true});
    } catch {
      reset(box, t.denied);
      return;
    }
    // Reference audio playing on the page would end up in the take.
    for (const a of document.querySelectorAll("audio")) a.pause();

    const chunks = [];
    const rec = new MediaRecorder(stream);
    rec.addEventListener("dataavailable", e => chunks.push(e.data));
    const elapsed = document.createElement("p");
    elapsed.setAttribute("aria-live", "off");
    const began = performance.now();
    const tick = () => {
      elapsed.textContent = t.elapsed
        .replace("{elapsed}", seconds((performance.now() - began) / 1000))
        .replace("{max}", max);
    };
    tick();
    const timer = setInterval(tick, 200);
    const limit = setTimeout(() => rec.state === "recording" && rec.stop(), max * 1000);
    start.hidden = true;
    panel.replaceChildren(elapsed, button(t.stop, () => rec.state === "recording" && rec.stop()));

    rec.addEventListener("stop", () => {
      clearInterval(timer);
      clearTimeout(limit);
      for (const track of stream.getTracks()) track.stop();
      const take = new Blob(chunks, {type: rec.mimeType});
      const url = URL.createObjectURL(take);
      const player = document.createElement("audio");
      player.controls = true;
      player.src = url;
      const keep = button(t.keep, () => send(box, take, url, [keep, discard]));
      const discard = button(t.discard, () => {
        URL.revokeObjectURL(url);
        reset(box);
      });
      panel.replaceChildren(player, keep, discard);
    });
    rec.start();
  };

  // send uploads a kept take. The reply, even a refusal (400, 409, 422),
  // is the segment: it replaces the segment on the page.
  const send = async (box, take, url, buttons) => {
    const t = texts();
    for (const b of buttons) b.disabled = true;
    const status = document.createElement("p");
    status.setAttribute("aria-busy", "true");
    status.textContent = t.sending;
    box.querySelector(".recorder-panel").append(status);
    const form = new FormData();
    form.append("audio", take, "recording");
    try {
      const res = await fetch(box.dataset.action, {method: "POST", body: form, headers: {"HX-Request": "true"}});
      if (!res.ok && ![400, 409, 422].includes(res.status)) throw new Error(res.status);
      const html = await res.text();
      URL.revokeObjectURL(url);
      htmx.swap(box.closest(".segment"), html, {swapStyle: "outerHTML"});
    } catch {
      status.remove();
      for (const b of buttons) b.disabled = false;
      const p = document.createElement("p");
      p.setAttribute("role", "alert");
      p.textContent = t.failed;
      box.querySelector(".recorder-panel").append(p);
    }
  };

  document.addEventListener("click", e => {
    const start = e.target.closest(".recorder [data-start]");
    if (start) record(start.closest(".recorder"));
  });
  // On load, and on every piece of page htmx puts in.
  document.addEventListener("htmx:load", e => show(e.detail.elt));
  show(document);
}
