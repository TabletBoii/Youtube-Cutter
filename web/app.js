"use strict";

const MIN_LEN = 0.05;
const PAD_COLORS = [
  ["var(--cobalt)", "#fff"],
  ["var(--mustard)", "#1a2033"],
  ["var(--pink)", "#fff"],
  ["var(--teal)", "#fff"],
];
const FORMAT_HINTS = {
  mp3: "Открывается везде",
  ogg: "Opus — лёгкий, как голосовые в Telegram",
  wav: "Без сжатия — для монтажа",
  m4a: "AAC — для iPhone и рингтонов",
};

const $ = (sel) => document.querySelector(sel);
const el = {
  form: $("#url-form"),
  url: $("#url"),
  openBtn: $("#open-btn"),
  urlStatus: $("#url-status"),
  editor: $("#editor"),
  playerNote: $("#player-note"),
  title: $("#video-title"),
  meta: $("#video-meta"),
  timeline: $("#timeline"),
  selection: $("#selection"),
  playhead: $("#playhead"),
  hStart: $("#handle-start"),
  hEnd: $("#handle-end"),
  viewFrom: $("#view-from"),
  viewTo: $("#view-to"),
  zoomBtn: $("#zoom-btn"),
  startInput: $("#start-input"),
  endInput: $("#end-input"),
  length: $("#length"),
  previewBtn: $("#preview-btn"),
  rangeStatus: $("#range-status"),
  formatHint: $("#format-hint"),
  normalize: $("#normalize"),
  fadeIn: $("#fade-in"),
  fadeOut: $("#fade-out"),
  cutBtn: $("#cut-btn"),
  cutStatus: $("#cut-status"),
  pads: $("#pads"),
  boardEmpty: $("#board-empty"),
  ttl: $("#ttl"),
  padTemplate: $("#pad-template"),
  connBanner: $("#conn-banner"),
  setup: $("#setup"),
  setupTitle: $("#setup-title"),
  setupMessage: $("#setup-message"),
  setupItems: $("#setup-items"),
  setupError: $("#setup-error"),
  setupRetry: $("#setup-retry"),
  shareBtn: $("#share-btn"),
  quitBtn: $("#quit-btn"),
  shareDialog: $("#share-dialog"),
  shareOff: $("#share-off"),
  shareOn: $("#share-on"),
  shareEnable: $("#share-enable"),
  shareDisable: $("#share-disable"),
  shareCopy: $("#share-copy"),
  shareQr: $("#share-qr"),
  shareUrl: $("#share-url"),
  shareStatus: $("#share-status"),
};

const state = {
  config: { max_clip_duration: 600, file_ttl_minutes: 60 },
  ready: false,
  pendingUrl: null,
  closed: false,
  info: null,
  start: 0,
  end: 0,
  view: { from: 0, to: 1 },
  zoomed: false,
  player: null,
  playerReady: false,
  previewEnd: null,
  padCount: 0,
};

function parseTime(text) {
  const t = String(text).trim().toLowerCase().replace(",", ".");
  if (!t) return NaN;
  if (t.includes(":")) {
    const parts = t.split(":");
    if (parts.length > 3 || parts.some((p) => p === "")) return NaN;
    const last = parts.pop();
    if (!parts.every((p) => /^\d+$/.test(p)) || !/^\d+(\.\d+)?$/.test(last)) return NaN;
    const sec = parseFloat(last);
    if (sec >= 60 || (parts.length === 2 && +parts[1] >= 60)) return NaN;
    return parts.reduce((acc, p) => acc * 60 + +p, 0) * 60 + sec;
  }
  const m = t.match(/^(?:(\d+(?:\.\d+)?)h)?(?:(\d+(?:\.\d+)?)m)?(?:(\d+(?:\.\d+)?)s?)?$/);
  if (!m || !(m[1] || m[2] || m[3])) return NaN;
  return (+m[1] || 0) * 3600 + (+m[2] || 0) * 60 + (+m[3] || 0);
}

function fmtTime(sec) {
  const cs = Math.round(sec * 100);
  const h = Math.floor(cs / 360000);
  const m = Math.floor((cs % 360000) / 6000);
  const s = Math.floor((cs % 6000) / 100);
  const c = cs % 100;
  const tail = `${String(s).padStart(2, "0")}.${String(c).padStart(2, "0")}`;
  return h ? `${h}:${String(m).padStart(2, "0")}:${tail}` : `${m}:${tail}`;
}

function fmtLen(sec) {
  return `${sec.toFixed(2).replace(".", ",")} с`;
}

function fmtDuration(sec) {
  const s = Math.round(sec);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const r = String(s % 60).padStart(2, "0");
  return h ? `${h}:${String(m).padStart(2, "0")}:${r}` : `${m}:${r}`;
}

const clamp = (v, lo, hi) => Math.min(Math.max(v, lo), hi);
const round3 = (v) => Math.round(v * 1000) / 1000;

async function api(path, options) {
  let resp;
  try {
    resp = await fetch(path, options);
  } catch {
    throw new Error("Сервер не отвечает — проверьте подключение");
  }
  let data = null;
  try {
    data = await resp.json();
  } catch {}
  if (!resp.ok) throw new Error((data && data.error) || `Ошибка сервера (${resp.status})`);
  return data;
}

function setStatus(node, text, kind) {
  node.textContent = text || "";
  if (kind) node.dataset.kind = kind;
  else delete node.dataset.kind;
}

let ytApiPromise = null;

function loadYouTubeApi() {
  if (!ytApiPromise) {
    ytApiPromise = new Promise((resolve) => {
      if (window.YT && window.YT.Player) return resolve(true);
      const timer = setTimeout(() => resolve(false), 10000);
      window.onYouTubeIframeAPIReady = () => {
        clearTimeout(timer);
        resolve(true);
      };
      const script = document.createElement("script");
      script.src = "https://www.youtube.com/iframe_api";
      script.onerror = () => {
        clearTimeout(timer);
        resolve(false);
      };
      document.head.append(script);
    });
  }
  return ytApiPromise;
}

function showPlayerNote(html) {
  el.playerNote.innerHTML = html;
  el.playerNote.hidden = !html;
}

async function setupPlayer(videoId, start) {
  showPlayerNote("");
  const ok = await loadYouTubeApi();
  const watchLink = `<a href="https://www.youtube.com/watch?v=${videoId}&t=${Math.floor(start)}s" target="_blank" rel="noopener">открыть на YouTube</a>`;
  if (!ok) {
    showPlayerNote(`Плеер YouTube не загрузился. Время можно ввести вручную или ${watchLink}.`);
    return;
  }
  if (state.player && state.playerReady) {
    state.player.cueVideoById({ videoId, startSeconds: start });
    return;
  }
  if (state.player) return;
  state.player = new YT.Player("player", {
    videoId,
    playerVars: { start: Math.floor(start), rel: 0, playsinline: 1, modestbranding: 1 },
    events: {
      onReady: () => {
        state.playerReady = true;
        el.playhead.hidden = false;
        if (state.info && state.info.id !== videoId) {
          state.player.cueVideoById({ videoId: state.info.id, startSeconds: state.start });
        }
      },
      onError: (e) => {
        const id = state.info ? state.info.id : videoId;
        const link = `<a href="https://www.youtube.com/watch?v=${id}" target="_blank" rel="noopener">открыть на YouTube</a>`;
        if (e.data === 101 || e.data === 150 || e.data === 153) {
          showPlayerNote(`Автор запретил встраивать это видео. Вырезать звук всё равно можно — подберите время вручную или ${link}.`);
        } else {
          showPlayerNote(`Плеер не смог открыть видео. Подберите время вручную или ${link}.`);
        }
      },
    },
  });
}

function playerTime() {
  if (!state.playerReady) return null;
  const t = state.player.getCurrentTime();
  return Number.isFinite(t) ? t : null;
}

function seek(t) {
  if (state.playerReady) state.player.seekTo(t, true);
}

function tick() {
  const t = playerTime();
  if (t !== null && state.info) {
    el.playhead.style.left = `${pct(t)}%`;
    el.playhead.hidden = t < state.view.from || t > state.view.to;
    if (state.previewEnd !== null && t >= state.previewEnd) {
      state.player.pauseVideo();
      state.previewEnd = null;
    }
  }
}
setInterval(tick, 50);

function previewSelection() {
  if (!state.playerReady) {
    setStatus(el.rangeStatus, "Плеер недоступен — прослушайте готовый звук на пульте");
    return;
  }
  seek(state.start);
  state.previewEnd = state.end;
  state.player.playVideo();
}

function pct(t) {
  const { from, to } = state.view;
  return ((t - from) / (to - from)) * 100;
}

function timeAtX(clientX) {
  const rect = el.timeline.getBoundingClientRect();
  const ratio = clamp((clientX - rect.left) / rect.width, 0, 1);
  return state.view.from + ratio * (state.view.to - state.view.from);
}

function setStart(t) {
  const dur = state.info.duration;
  t = round3(clamp(t, 0, dur - MIN_LEN));
  if (t > state.end - MIN_LEN) state.end = round3(Math.min(dur, t + Math.max(state.end - state.start, 1)));
  state.start = t;
}

function setEnd(t) {
  const dur = state.info.duration;
  t = round3(clamp(t, MIN_LEN, dur));
  if (t < state.start + MIN_LEN) state.start = round3(Math.max(0, t - Math.max(state.end - state.start, 1)));
  state.end = t;
}

function computeView() {
  const dur = state.info.duration;
  if (!state.zoomed) {
    state.view = { from: 0, to: dur };
  } else {
    const len = state.end - state.start;
    const pad = Math.max(1, len * 0.5);
    state.view = { from: Math.max(0, state.start - pad), to: Math.min(dur, state.end + pad) };
  }
}

function render() {
  if (!state.info) return;
  const { start, end } = state;
  const a = clamp(pct(start), 0, 100);
  const b = clamp(pct(end), 0, 100);
  el.selection.style.left = `${a}%`;
  el.selection.style.width = `${Math.max(b - a, 0)}%`;
  el.hStart.style.left = `${a}%`;
  el.hEnd.style.left = `${b}%`;
  el.hStart.hidden = pct(start) < 0 || pct(start) > 100;
  el.hEnd.hidden = pct(end) < 0 || pct(end) > 100;

  for (const [handle, value] of [[el.hStart, start], [el.hEnd, end]]) {
    handle.setAttribute("aria-valuemin", "0");
    handle.setAttribute("aria-valuemax", String(state.info.duration));
    handle.setAttribute("aria-valuenow", String(value));
    handle.setAttribute("aria-valuetext", fmtTime(value));
  }

  if (document.activeElement !== el.startInput) el.startInput.value = fmtTime(start);
  if (document.activeElement !== el.endInput) el.endInput.value = fmtTime(end);
  el.startInput.removeAttribute("aria-invalid");
  el.endInput.removeAttribute("aria-invalid");

  const len = end - start;
  el.length.textContent = fmtLen(len);
  const over = len > state.config.max_clip_duration;
  el.length.dataset.over = String(over);
  el.cutBtn.disabled = over;
  setStatus(el.rangeStatus, over ? `Отрезок длиннее ${state.config.max_clip_duration} с — сократите его` : "");

  el.viewFrom.textContent = fmtTime(state.view.from);
  el.viewTo.textContent = fmtTime(state.view.to);
  el.zoomBtn.textContent = state.zoomed ? "Показать всё видео" : "Приблизить к отрезку";
}

function update(fn) {
  fn();
  render();
}

function bindHandle(handle, which) {
  handle.addEventListener("pointerdown", (e) => {
    e.preventDefault();
    e.stopPropagation();
    handle.setPointerCapture(e.pointerId);
    handle.focus();
    const move = (ev) => update(() => (which === "start" ? setStart : setEnd)(timeAtX(ev.clientX)));
    const up = () => {
      handle.removeEventListener("pointermove", move);
      handle.removeEventListener("pointerup", up);
      handle.removeEventListener("pointercancel", up);
      seek(which === "start" ? state.start : state.end);
      if (state.zoomed) update(computeView);
    };
    handle.addEventListener("pointermove", move);
    handle.addEventListener("pointerup", up);
    handle.addEventListener("pointercancel", up);
  });

  handle.addEventListener("keydown", (e) => {
    const step = e.shiftKey ? 1 : 0.1;
    const cur = which === "start" ? state.start : state.end;
    const set = which === "start" ? setStart : setEnd;
    const map = {
      ArrowLeft: cur - step,
      ArrowDown: cur - step,
      ArrowRight: cur + step,
      ArrowUp: cur + step,
      PageDown: cur - 5,
      PageUp: cur + 5,
      Home: 0,
      End: state.info.duration,
    };
    if (!(e.key in map)) return;
    e.preventDefault();
    update(() => set(map[e.key]));
    seek(which === "start" ? state.start : state.end);
  });
}

bindHandle(el.hStart, "start");
bindHandle(el.hEnd, "end");

el.timeline.addEventListener("pointerdown", (e) => {
  if (e.target.classList.contains("handle") || !state.info) return;
  seek(timeAtX(e.clientX));
});

el.zoomBtn.addEventListener("click", () =>
  update(() => {
    state.zoomed = !state.zoomed;
    computeView();
  })
);

function commitInput(input, which) {
  const t = parseTime(input.value);
  if (!Number.isFinite(t)) {
    input.setAttribute("aria-invalid", "true");
    setStatus(el.rangeStatus, "Время пишется так: 1:23.5, 83.5 или 1m23s");
    return;
  }
  update(() => {
    (which === "start" ? setStart : setEnd)(t);
    if (state.zoomed) computeView();
  });
  input.value = fmtTime(which === "start" ? state.start : state.end);
}

for (const [input, which] of [[el.startInput, "start"], [el.endInput, "end"]]) {
  input.addEventListener("change", () => commitInput(input, which));
  input.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      commitInput(input, which);
      seek(which === "start" ? state.start : state.end);
    }
  });
  input.addEventListener("blur", () => {
    if (input.getAttribute("aria-invalid") !== "true") render();
  });
}

document.querySelectorAll(".nudge").forEach((btn) =>
  btn.addEventListener("click", () => {
    const which = btn.dataset.target;
    const delta = parseFloat(btn.dataset.delta);
    update(() => {
      if (which === "start") setStart(state.start + delta);
      else setEnd(state.end + delta);
      if (state.zoomed) computeView();
    });
    seek(which === "start" ? state.start : state.end);
  })
);

function takeFromPlayer(which) {
  const t = playerTime();
  if (t === null) {
    setStatus(el.rangeStatus, "Плеер ещё не готов — введите время вручную");
    return;
  }
  update(() => {
    (which === "start" ? setStart : setEnd)(t);
    if (state.zoomed) computeView();
  });
}

document.querySelectorAll("[data-take]").forEach((btn) =>
  btn.addEventListener("click", () => takeFromPlayer(btn.dataset.take))
);
el.previewBtn.addEventListener("click", previewSelection);

async function openVideo(url) {
  if (!state.ready) {
    state.pendingUrl = url;
    setStatus(el.urlStatus, "Ссылка откроется сама, как только программа будет готова");
    return;
  }
  setStatus(el.urlStatus, "Получаю данные о видео…");
  el.openBtn.disabled = true;
  try {
    const info = await api(`/api/info?url=${encodeURIComponent(url)}`);
    state.info = info;
    const start = info.start ?? 0;
    state.start = round3(Math.min(start, Math.max(0, info.duration - MIN_LEN)));
    state.end = round3(Math.min(info.duration, state.start + 5));
    state.zoomed = info.duration > 600;
    computeView();

    el.title.textContent = info.title;
    el.meta.textContent = [info.uploader, fmtDuration(info.duration)].filter(Boolean).join(", ");
    el.editor.hidden = false;
    setStatus(el.urlStatus, "");
    render();
    setupPlayer(info.id, state.start);
  } catch (err) {
    setStatus(el.urlStatus, err.message, "error");
  } finally {
    el.openBtn.disabled = false;
  }
}

el.form.addEventListener("submit", (e) => {
  e.preventDefault();
  const url = el.url.value.trim();
  if (url) openVideo(url);
});

el.url.addEventListener("paste", () => {
  setTimeout(() => {
    const url = el.url.value.trim();
    if (/youtu\.?be/i.test(url)) openVideo(url);
  });
});

function selectedFormat() {
  return document.querySelector('input[name="format"]:checked').value;
}

function updateFormatHint() {
  el.formatHint.textContent = FORMAT_HINTS[selectedFormat()];
}

document.querySelectorAll('input[name="format"]').forEach((r) => r.addEventListener("change", updateFormatHint));
updateFormatHint();

const players = new Map();

function stopPad(pad) {
  const audio = players.get(pad);
  if (audio) {
    audio.pause();
    audio.currentTime = 0;
  }
  pad.dataset.playing = "false";
  pad.querySelector(".pad-hit").style.setProperty("--p", 0);
}

function togglePad(pad) {
  if (pad.dataset.state !== "ready") return;
  const audio = players.get(pad);
  if (pad.dataset.playing === "true") {
    stopPad(pad);
    return;
  }
  audio.currentTime = 0;
  pad.dataset.playing = "true";
  audio.play().catch(() => stopPad(pad));
}

function renumberPads() {
  const pads = [...el.pads.children];
  pads.forEach((pad, i) => {
    pad.querySelector(".pad-key").textContent = i < 9 ? String(i + 1) : "";
  });
  el.boardEmpty.hidden = pads.length > 0;
}

function createPad(job) {
  const pad = el.padTemplate.content.firstElementChild.cloneNode(true);
  const [bg, ink] = PAD_COLORS[state.padCount++ % PAD_COLORS.length];
  pad.style.setProperty("--pad", bg);
  pad.style.setProperty("--pad-ink", ink);
  const hit = pad.querySelector(".pad-hit");
  hit.disabled = true;
  pad.querySelector(".pad-len").textContent = fmtLen(job.end - job.start);
  pad.querySelector(".pad-name").textContent = job.title || state.info.title;
  pad.querySelector(".pad-range").textContent = `${fmtTime(job.start)}–${fmtTime(job.end)}`;
  pad.querySelector(".pad-message").textContent = "В очереди";
  hit.addEventListener("click", () => togglePad(pad));
  pad.querySelector(".pad-remove").addEventListener("click", () => {
    stopPad(pad);
    players.delete(pad);
    pad.dataset.removed = "true";
    pad.remove();
    renumberPads();
  });
  el.pads.prepend(pad);
  renumberPads();
  return pad;
}

function markPadReady(pad, job) {
  pad.dataset.state = "ready";
  const hit = pad.querySelector(".pad-hit");
  hit.disabled = false;
  hit.style.setProperty("--p", 0);
  hit.setAttribute("aria-label", `Прослушать: ${job.title}, ${fmtTime(job.start)}–${fmtTime(job.end)}`);
  pad.querySelector(".pad-message").textContent = "";
  pad.querySelector(".pad-range").textContent = `${fmtTime(job.start)}–${fmtTime(job.end)}`;
  const link = pad.querySelector(".pad-download");
  link.href = job.file_url;
  link.setAttribute("download", job.filename);
  link.textContent = `Скачать ${job.format}`;
  link.hidden = false;

  const audio = new Audio(`${job.file_url}?inline=1`);
  audio.preload = "auto";
  audio.addEventListener("timeupdate", () => {
    if (audio.duration) hit.style.setProperty("--p", audio.currentTime / audio.duration);
  });
  audio.addEventListener("ended", () => stopPad(pad));
  players.set(pad, audio);
}

function markPadError(pad, message) {
  pad.dataset.state = "error";
  pad.querySelector(".pad-hit").style.setProperty("--p", 0);
  pad.querySelector(".pad-message").textContent = message;
}

async function pollJob(job, pad) {
  const hit = pad.querySelector(".pad-hit");
  let failures = 0;
  while (!pad.dataset.removed) {
    await new Promise((r) => setTimeout(r, 600));
    try {
      job = await api(`/api/clips/${job.id}`);
      failures = 0;
    } catch (err) {
      if (++failures >= 5) return markPadError(pad, err.message);
      continue;
    }
    hit.style.setProperty("--p", job.progress);
    pad.querySelector(".pad-message").textContent = job.message || "";
    if (job.title) pad.querySelector(".pad-name").textContent = job.title;
    if (job.status === "done") return markPadReady(pad, job);
    if (job.status === "error") return markPadError(pad, job.message);
  }
}

async function cut() {
  if (!state.info) return;
  el.cutBtn.disabled = true;
  setStatus(el.cutStatus, "Отправляю…");
  try {
    const job = await api("/api/clips", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        url: `https://youtu.be/${state.info.id}`,
        start: state.start,
        end: state.end,
        format: selectedFormat(),
        normalize: el.normalize.checked,
        fade_in: parseFloat(el.fadeIn.value) || 0,
        fade_out: parseFloat(el.fadeOut.value) || 0,
      }),
    });
    setStatus(el.cutStatus, "Звук появится на пульте ниже");
    const pad = createPad({ ...job, title: state.info.title });
    pollJob(job, pad);
  } catch (err) {
    setStatus(el.cutStatus, err.message, "error");
  } finally {
    el.cutBtn.disabled = state.end - state.start > state.config.max_clip_duration;
  }
}

el.cutBtn.addEventListener("click", cut);

document.addEventListener("keydown", (e) => {
  if (e.ctrlKey || e.metaKey || e.altKey) return;
  const tag = e.target.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || e.target.isContentEditable) return;
  if (e.target.getAttribute("role") === "slider" && e.key.startsWith("Arrow")) return;

  if (state.info && e.code === "KeyI") takeFromPlayer("start");
  else if (state.info && e.code === "KeyO") takeFromPlayer("end");
  else if (state.info && e.code === "KeyP") previewSelection();
  else if (/^Digit[1-9]$/.test(e.code)) {
    const pad = el.pads.children[+e.code.slice(5) - 1];
    if (pad) togglePad(pad);
  } else return;
  e.preventDefault();
});

const COMPONENTS = {
  "yt-dlp": "загрузчик с YouTube",
  ffmpeg: "обработка звука",
  deno: "помогает загрузчику проходить проверки YouTube",
};

function fmtMB(bytes) {
  return (bytes / 1048576).toFixed(bytes < 10485760 ? 1 : 0).replace(".", ",");
}

function renderSetup(setup) {
  if (setup.ready) {
    el.setup.hidden = true;
    if (!state.ready) {
      state.ready = true;
      setStatus(el.urlStatus, "");
      if (state.pendingUrl) {
        const url = state.pendingUrl;
        state.pendingUrl = null;
        openVideo(url);
      }
    }
    return;
  }
  state.ready = false;
  el.setup.hidden = false;
  const downloading = (setup.items || []).length > 0;
  el.setupTitle.textContent = downloading ? "Первый запуск" : "Подготовка к работе";
  el.setupMessage.textContent = setup.message || "";
  el.setupError.hidden = !setup.error;
  el.setupError.textContent = setup.error || "";
  el.setupRetry.hidden = setup.busy || !setup.error;

  el.setupItems.replaceChildren(
    ...(setup.items || []).map((item) => {
      const li = document.createElement("li");
      li.className = "setup-item";
      li.dataset.state = item.state;
      const name = document.createElement("span");
      name.className = "setup-name";
      name.textContent = item.name;
      const what = document.createElement("span");
      what.className = "setup-what";
      what.textContent = COMPONENTS[item.name] || "";
      const amount = document.createElement("span");
      amount.className = "setup-amount";
      if (item.state === "done") amount.textContent = "готово";
      else if (item.state === "error") amount.textContent = "ошибка";
      else if (item.total > 0) amount.textContent = `${fmtMB(item.done)} из ${fmtMB(item.total)} МБ`;
      else amount.textContent = item.state === "waiting" ? "в очереди" : "начинаю…";
      const bar = document.createElement("span");
      bar.className = "setup-bar";
      const frac = item.state === "done" ? 1 : item.total > 0 ? item.done / item.total : 0;
      bar.style.setProperty("--p", frac);
      li.append(name, what, amount, bar);
      return li;
    })
  );
}

el.setupRetry.addEventListener("click", () => {
  el.setupRetry.hidden = true;
  el.setupError.hidden = true;
  api("/api/setup/retry", { method: "POST" }).catch((err) => setStatus(el.setupError, err.message, "error"));
});

function showBanner(text) {
  el.connBanner.textContent = text || "";
  el.connBanner.hidden = !text;
}

function showClosed() {
  state.closed = true;
  showBanner("Программа выключена. Чтобы продолжить, запустите «Нарезку звуков» снова и обновите страницу.");
  el.cutBtn.disabled = true;
  el.openBtn.disabled = true;
}

function connectEvents() {
  if (!window.EventSource) {
    api("/api/setup").then(renderSetup).catch(() => {});
    return;
  }
  const source = new EventSource("/api/events");
  let lostTimer = null;
  source.addEventListener("status", (e) => {
    clearTimeout(lostTimer);
    lostTimer = null;
    if (!state.closed) showBanner("");
    renderSetup(JSON.parse(e.data).setup);
  });
  source.addEventListener("bye", () => {
    source.close();
    showClosed();
  });
  source.addEventListener("error", () => {
    if (state.closed || lostTimer) return;
    lostTimer = setTimeout(() => {
      if (!state.closed) showBanner("Нет связи с программой. Если вы её закрыли — запустите снова, страница подключится сама.");
    }, 2500);
  });
}

function renderShare(lan) {
  el.shareOff.hidden = lan.enabled;
  el.shareOn.hidden = !lan.enabled;
  if (lan.enabled) {
    el.shareUrl.textContent = lan.url;
    el.shareQr.src = `/api/lan/qr.png?t=${Date.now()}`;
  }
}

el.shareBtn.addEventListener("click", async () => {
  setStatus(el.shareStatus, "");
  try {
    renderShare(await api("/api/lan"));
  } catch (err) {
    setStatus(el.shareStatus, err.message, "error");
  }
  el.shareDialog.showModal();
});

async function toggleShare(enable) {
  setStatus(el.shareStatus, enable ? "Включаю…" : "");
  try {
    renderShare(
      await api("/api/lan", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enable }),
      })
    );
    setStatus(el.shareStatus, "");
  } catch (err) {
    setStatus(el.shareStatus, err.message, "error");
  }
}

el.shareEnable.addEventListener("click", () => toggleShare(true));
el.shareDisable.addEventListener("click", () => toggleShare(false));
el.shareCopy.addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(el.shareUrl.textContent);
    setStatus(el.shareStatus, "Ссылка скопирована");
  } catch {
    setStatus(el.shareStatus, "Не получилось скопировать — выделите ссылку вручную");
  }
});

let quitArmed = null;
el.quitBtn.addEventListener("click", async () => {
  if (!quitArmed) {
    el.quitBtn.textContent = "Точно выключить?";
    quitArmed = setTimeout(() => {
      el.quitBtn.textContent = "Выключить";
      quitArmed = null;
    }, 4000);
    return;
  }
  clearTimeout(quitArmed);
  el.quitBtn.disabled = true;
  try {
    await api("/api/shutdown", { method: "POST" });
  } catch {}
  showClosed();
});

function fmtTTL(minutes) {
  if (minutes % 60 !== 0) return `${minutes} мин`;
  const h = minutes / 60;
  const word = h % 10 === 1 && h % 100 !== 11 ? "час" : [2, 3, 4].includes(h % 10) && ![12, 13, 14].includes(h % 100) ? "часа" : "часов";
  return h === 1 ? "час" : `${h} ${word}`;
}

api("/api/config")
  .then((cfg) => {
    state.config = cfg;
    el.ttl.textContent = fmtTTL(cfg.file_ttl_minutes);
    el.shareBtn.hidden = !cfg.can_share;
    el.quitBtn.hidden = !cfg.can_shutdown;
    render();
  })
  .catch(() => {});

connectEvents();

renumberPads();

window.ytcOpen = (url) => {
  el.url.value = url;
  openVideo(url);
};

const initial = new URLSearchParams(location.search).get("url");
if (initial) {
  history.replaceState(null, "", location.pathname);
  window.ytcOpen(initial);
}
