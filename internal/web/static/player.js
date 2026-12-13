// The player of the sentence's reference audio, on the practice page (S3,
// FR-PRA-04, 05): play and pause, a waveform that fills as the audio plays,
// the time, and the speed. Without JavaScript the page keeps the browser's
// own controls.
//
// This file is a module (type="module" in the page): its names stay in it.

const player = document.querySelector("[data-player]");
if (player) {
  setUpPlayer(player);
}

// setUpPlayer replaces the browser's controls of the player's <audio> with
// ours, and makes them work.
function setUpPlayer(player) {
  const audio = player.querySelector("audio");
  const playButton = player.querySelector("[data-play]");
  const canvas = player.querySelector("[data-wave]");
  const time = player.querySelector("[data-time]");
  const speedButtons = player.querySelectorAll("[data-speed]");
  let peaks = null; // the waveform, once loaded: see loudness

  audio.controls = false;
  player.querySelector(".player-controls").hidden = false;
  player.querySelector("[data-speeds]").hidden = false;

  // draw shows how far the audio has played: the waveform, filled up to
  // that point, and the time.
  function draw() {
    let played = 0;
    if (audio.duration) {
      played = audio.currentTime / audio.duration;
    }
    drawWave(canvas, peaks, played);
    time.textContent = clock(audio.currentTime) + " / " + clock(audio.duration);
  }

  // drawWhilePlaying redraws at every frame of the screen, until the audio
  // stops.
  function drawWhilePlaying() {
    draw();
    if (!audio.paused) {
      requestAnimationFrame(drawWhilePlaying);
    }
  }

  // stopped shows the play button again, when the audio is paused or ends.
  function stopped() {
    playButton.classList.remove("playing");
    playButton.setAttribute("aria-label", playButton.dataset.playLabel);
    draw();
  }

  playButton.addEventListener("click", function () {
    if (audio.paused) {
      audio.play(); // after the end, it plays again from the start
    } else {
      audio.pause();
    }
  });

  audio.addEventListener("play", function () {
    playButton.classList.add("playing");
    playButton.setAttribute("aria-label", playButton.dataset.pauseLabel);
    drawWhilePlaying();
  });
  audio.addEventListener("pause", stopped);
  audio.addEventListener("ended", stopped);
  audio.addEventListener("loadedmetadata", draw);
  audio.addEventListener("seeked", draw);
  window.addEventListener("resize", draw);

  // Clicking the waveform jumps to that point (D186).
  canvas.addEventListener("click", function (event) {
    if (audio.duration) {
      audio.currentTime = event.offsetX / canvas.clientWidth * audio.duration;
    }
  });

  for (const button of speedButtons) {
    button.addEventListener("click", function () {
      audio.playbackRate = Number(button.dataset.speed);
      for (const other of speedButtons) {
        other.setAttribute("aria-pressed", other === button ? "true" : "false");
      }
    });
  }

  draw(); // flat bars, until the waveform is loaded
  loadWave(audio.currentSrc || audio.src).then(function (loaded) {
    peaks = loaded;
    draw();
  });
}

// loadWave decodes the audio file at url, and returns its waveform: see
// loudness. If the browser can't decode it, it returns null, and the
// waveform stays flat bars.
async function loadWave(url) {
  try {
    const response = await fetch(url); // from the cache: the player has loaded it
    const data = await response.arrayBuffer();
    const decoder = new OfflineAudioContext(1, 1, 44100);
    const decoded = await decoder.decodeAudioData(data);
    return loudness(decoded.getChannelData(0), 600);
  } catch {
    return null;
  }
}

// loudness splits the samples of the audio into n stretches and returns
// the loudest sample of each, scaled so that the loudest of all is 1.
function loudness(samples, n) {
  const size = Math.ceil(samples.length / n);
  const result = [];
  let top = 0;
  for (let i = 0; i < n; i++) {
    let loudest = 0;
    for (let j = i * size; j < (i + 1) * size && j < samples.length; j++) {
      loudest = Math.max(loudest, Math.abs(samples[j]));
    }
    result.push(loudest);
    top = Math.max(top, loudest);
  }
  if (top > 0) {
    for (let i = 0; i < n; i++) {
      result[i] = result[i] / top;
    }
  }
  return result;
}

// drawWave draws the waveform on the canvas, as a bar every 5 pixels: the
// bars before played (0 to 1) in the canvas's colour, the others in its
// --wave-rest colour. Without peaks, the bars are flat.
function drawWave(canvas, peaks, played) {
  const width = canvas.clientWidth;
  const height = canvas.clientHeight;

  // A canvas has its own pixels: give it as many as the screen has under
  // it, so that it stays sharp, then draw in the page's pixels.
  const scale = window.devicePixelRatio || 1;
  if (canvas.width !== Math.round(width * scale)) {
    canvas.width = Math.round(width * scale);
    canvas.height = Math.round(height * scale);
  }
  const ctx = canvas.getContext("2d");
  ctx.setTransform(scale, 0, 0, scale, 0, 0);
  ctx.clearRect(0, 0, width, height);

  // The colours come from the stylesheet, so they follow the theme.
  const style = getComputedStyle(canvas);
  const playedColour = style.color;
  const restColour = style.getPropertyValue("--wave-rest");

  const bars = Math.max(10, Math.floor(width / 5));
  const step = width / bars;
  for (let i = 0; i < bars; i++) {
    let level = 0.15;
    if (peaks) {
      level = peaks[Math.floor(i / bars * peaks.length)];
    }
    const barHeight = Math.max(2, level * height);
    if ((i + 0.5) / bars <= played) {
      ctx.fillStyle = playedColour;
    } else {
      ctx.fillStyle = restColour;
    }
    ctx.fillRect(i * step, (height - barHeight) / 2, step - 2, barHeight);
  }
}

// clock writes seconds as minutes and seconds, e.g. 75 → "1:15".
function clock(seconds) {
  const whole = Math.max(0, Math.floor(seconds || 0));
  const minutes = Math.floor(whole / 60);
  const rest = whole % 60;
  return minutes + ":" + String(rest).padStart(2, "0");
}
