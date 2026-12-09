// Practice (S3): the player of the reference audio, and the recording
// area. Without JavaScript the page keeps the browser's own player, and a
// note says that recording needs it.
{
  const lang = document.documentElement.lang;

  // ---- The player (FR-PRA-04, 05) -------------------------------------
  // Play and pause, a waveform that fills as the audio plays (click it to
  // jump), the time, and the speed. The waveform is drawn from the audio
  // itself, decoded in the browser; if that fails, flat bars still show
  // the progress.

  const clock = s => {
    s = Math.max(0, Math.floor(s || 0));
    return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
  };

  // peaksOf returns the loudest sample of each of n stretches of the
  // audio, scaled so that the loudest is 1.
  const peaksOf = (samples, n) => {
    const peaks = new Float32Array(n);
    const size = Math.ceil(samples.length / n);
    let top = 0;
    for (let i = 0; i < n; i++) {
      let m = 0;
      for (let j = i * size, end = Math.min(samples.length, j + size); j < end; j++) {
        m = Math.max(m, Math.abs(samples[j]));
      }
      peaks[i] = m;
      top = Math.max(top, m);
    }
    return top ? peaks.map(v => v / top) : peaks;
  };

  const player = box => {
    const audio = box.querySelector("audio");
    const play = box.querySelector("[data-play]");
    const canvas = box.querySelector("[data-wave]");
    const time = box.querySelector("[data-time]");
    audio.controls = false;
    box.querySelector(".player-controls").hidden = false;
    box.querySelector("[data-speeds]").hidden = false;

    let peaks = null;
    const draw = () => {
      const ratio = window.devicePixelRatio || 1;
      const w = canvas.clientWidth, h = canvas.clientHeight;
      if (canvas.width !== Math.round(w * ratio)) {
        canvas.width = Math.round(w * ratio);
        canvas.height = Math.round(h * ratio);
      }
      const ctx = canvas.getContext("2d");
      ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
      ctx.clearRect(0, 0, w, h);
      // The colours come from the stylesheet, so they follow the theme.
      const style = getComputedStyle(canvas);
      const done = style.color, rest = style.getPropertyValue("--wave-rest").trim();
      const bars = Math.max(10, Math.floor(w / 5)), step = w / bars;
      const played = audio.duration ? audio.currentTime / audio.duration : 0;
      for (let i = 0; i < bars; i++) {
        const v = peaks ? peaks[Math.floor(i * peaks.length / bars)] : 0.15;
        const bar = Math.max(2, v * h);
        ctx.fillStyle = (i + 0.5) / bars <= played ? done : rest;
        ctx.fillRect(i * step, (h - bar) / 2, Math.max(1, step - 2), bar);
      }
      time.textContent = clock(audio.currentTime) + " / " + clock(audio.duration);
    };

    let frame = 0;
    const animate = () => {
      draw();
      frame = requestAnimationFrame(animate);
    };
    const playing = on => {
      play.classList.toggle("playing", on);
      play.setAttribute("aria-label", on ? play.dataset.pauseLabel : play.dataset.playLabel);
      cancelAnimationFrame(frame);
      on ? animate() : draw();
    };
    audio.addEventListener("play", () => playing(true));
    audio.addEventListener("pause", () => playing(false));
    audio.addEventListener("ended", () => playing(false));
    audio.addEventListener("loadedmetadata", draw);
    audio.addEventListener("seeked", draw);
    // At the end, play starts again from the beginning.
    play.addEventListener("click", () => audio.paused ? audio.play() : audio.pause());
    canvas.addEventListener("click", e => {
      if (audio.duration) audio.currentTime = e.offsetX / canvas.clientWidth * audio.duration;
    });
    for (const b of box.querySelectorAll("[data-speed]")) {
      b.addEventListener("click", () => {
        audio.playbackRate = Number(b.dataset.speed);
        for (const other of box.querySelectorAll("[data-speed]")) other.setAttribute("aria-pressed", String(other === b));
      });
    }
    window.addEventListener("resize", draw);
    draw();

    (async () => {
      try {
        const data = await (await fetch(audio.currentSrc || audio.src)).arrayBuffer();
        const decoder = new (window.OfflineAudioContext || window.webkitOfflineAudioContext)(1, 1, 44100);
        peaks = peaksOf((await decoder.decodeAudioData(data)).getChannelData(0), 600);
      } catch {
        // No waveform: flat bars.
      }
      draw();
    })();
  };

  for (const box of document.querySelectorAll("[data-player]")) player(box);

  // ---- The recording area (FR-PRA-06…16) ------------------------------
  // One state at a time in #take: the page holds the states the browser
  // decides alone, in <template> elements; the server's reply to a take is
  // another state. Recording and scoring are exclusive (FR-PRA-11).

  const takeArea = area => {
    const status = document.getElementById("take-status");
    const supported = !!(window.MediaRecorder && navigator.mediaDevices && navigator.mediaDevices.getUserMedia);
    let busy = false; // recording or scoring
    let take = null; // the last take sent: Retry sends it again (D144), the result plays it (FR-PRA-13)
    let recorder = null;
    let keyboard = false; // the learner is working the area: focus follows the states

    // show puts a state in the area, announces it (NFR-ACC-04), and moves the
    // focus to its first button, so the keyboard can go on (NFR-ACC-02).
    const show = content => {
      area.replaceChildren(content);
      const root = area.querySelector("[data-announce]");
      status.textContent = root ? root.dataset.announce : "";
      const first = area.querySelector("button, a");
      if (keyboard && first) first.focus();
    };
    const state = name => show(document.getElementById("take-" + name).content.cloneNode(true));

    // meter measures a take's sound as the server does (D132): the time
    // from its first moment above the silence threshold to its last. A
    // silent take has none, and a click alone almost none (FR-PRA-09). Its
    // audio context is made on the click: browsers start one only on a
    // user's action.
    const meter = threshold => {
      const Context = window.AudioContext || window.webkitAudioContext;
      const ctx = new Context();
      const level = 10 ** (threshold / 20); // dBFS to a sample's value
      const every = 40; // ms between readings
      let first = -1, last = -1, timer = 0;
      return {
        listen(stream) {
          const analyser = ctx.createAnalyser();
          analyser.fftSize = 2048;
          ctx.createMediaStreamSource(stream).connect(analyser);
          const samples = new Float32Array(analyser.fftSize);
          timer = setInterval(() => {
            analyser.getFloatTimeDomainData(samples);
            if (samples.some(v => Math.abs(v) >= level)) {
              const now = performance.now();
              if (first < 0) first = now;
              last = now;
            }
          }, every);
        },
        // sound returns the seconds between the first and last loud
        // moments; Infinity, "don't know", if the context never ran: then
        // the server decides.
        sound() {
          if (ctx.state !== "running") return Infinity;
          return first < 0 ? 0 : (last - first + every) / 1000;
        },
        close() {
          clearInterval(timer);
          ctx.close();
        },
      };
    };

    const record = async () => {
      if (busy) return;
      busy = true;
      const level = meter(Number(area.dataset.silence));
      let stream;
      try {
        stream = await navigator.mediaDevices.getUserMedia({audio: true});
      } catch (e) {
        level.close();
        busy = false;
        // Denied, now or before: browsers don't ask again (FR-PRA-07, D137).
        // State names stay literal: a test checks each has its template.
        if (["NotFoundError", "OverconstrainedError"].includes(e && e.name)) state("no-mic");
        else state("blocked");
        return;
      }
      for (const a of document.querySelectorAll("audio")) a.pause(); // FR-PRA-06
      level.listen(stream);
      const chunks = [];
      const rec = new MediaRecorder(stream);
      rec.addEventListener("dataavailable", e => e.data.size && chunks.push(e.data));

      const max = Number(area.dataset.max), min = Number(area.dataset.min);
      state("recording");
      const elapsed = area.querySelector("[data-elapsed-time]");
      const began = performance.now();
      const tick = () => {
        const s = (performance.now() - began) / 1000;
        elapsed.textContent = area.dataset.elapsed
          .replace("{elapsed}", s.toLocaleString(lang, {minimumFractionDigits: 1, maximumFractionDigits: 1}))
          .replace("{max}", max.toLocaleString(lang, {maximumFractionDigits: 1}));
      };
      tick();
      const timer = setInterval(tick, 200);
      const limit = setTimeout(() => rec.state === "recording" && rec.stop(), max * 1000); // FR-PRA-08

      rec.addEventListener("stop", () => {
        clearInterval(timer);
        clearTimeout(limit);
        for (const track of stream.getTracks()) track.stop();
        const sound = level.sound();
        level.close();
        recorder = null;
        const blob = new Blob(chunks, {type: rec.mimeType});
        if ((performance.now() - began) / 1000 < min || sound < min || !blob.size) { // FR-PRA-09
          busy = false;
          state("short");
          return;
        }
        if (take) URL.revokeObjectURL(take.url);
        take = {blob, url: URL.createObjectURL(blob)};
        send(); // FR-PRA-10
      });
      recorder = rec;
      rec.start();
    };

    // send sends the take and shows the reply: the result, "too short",
    // "nothing recognised" or "busy". Anything else, or no reply, is the
    // error state, with Retry (FR-PRA-16).
    const send = async () => {
      busy = true;
      state("scoring");
      const form = new FormData();
      form.append("audio", take.blob, "recording");
      try {
        const res = await fetch(area.dataset.action, {method: "POST", body: form, headers: {"HX-Request": "true"}});
        if (![200, 422, 503].includes(res.status)) throw new Error(String(res.status));
        const reply = document.createElement("template");
        reply.innerHTML = await res.text();
        const own = reply.content.querySelector("[data-own]");
        if (own) {
          const mine = document.createElement("audio");
          mine.controls = true;
          mine.src = take.url;
          own.append(mine);
          own.hidden = false;
        }
        show(reply.content);
      } catch {
        state("error");
      }
      busy = false;
    };

    area.addEventListener("click", e => {
      keyboard = e.detail === 0; // a click from the keyboard has no mouse clicks
      if (e.target.closest("[data-record]")) record();
      else if (e.target.closest("[data-stop]")) recorder && recorder.state === "recording" && recorder.stop();
      else if (e.target.closest("[data-retry]") && take && !busy) send();
    });
    // The take lives only on this page (FR-PRA-13).
    window.addEventListener("pagehide", () => take && URL.revokeObjectURL(take.url));
    if (!supported) state("unsupported");
  };

  const area = document.getElementById("take");
  if (area) takeArea(area);
}
