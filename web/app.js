import { HEIGHT, PALETTE, WIDTH, quantizeRGBA } from "/quantize.mjs";

const $ = (selector) => document.querySelector(selector);
const titleInput = $("#page-title");
const frame = $("#frame");
const toast = $("#toast");
const swatches = $("#swatches");
const widgetList = $("#widget-list");
const pageList = $("#page-list");
const simPanel = $("#simulator-result");

let config;
let scenes = [];
let activeId = "agenda";
let renderVersion = 0;
let imageURL = "";
let toastTimer;

function announce(message) {
  toast.textContent = message;
  toast.classList.add("visible");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toast.classList.remove("visible"), 2400);
}

function activeScene() {
  return scenes.find((scene) => scene.id === activeId);
}

function paintPages() {
  pageList.replaceChildren();
  for (const scene of scenes) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "page-card";
    button.setAttribute("aria-current", scene.id === activeId ? "page" : "false");
    button.setAttribute("aria-label", `Edit ${scene.title}`);
    const thumb = document.createElement("span");
    thumb.className = `page-thumb ${scene.kind === "gallery" ? "gallery" : ""}`;
    thumb.dataset.ink = scene.accent.toUpperCase();
    const copy = document.createElement("span");
    const cardTitle = document.createElement("span");
    cardTitle.className = "page-card-title";
    cardTitle.textContent = scene.title;
    const cardMeta = document.createElement("span");
    cardMeta.className = "page-card-meta";
    cardMeta.textContent = scene.kind === "gallery" ? "Gallery page" : "Agenda page";
    copy.append(cardTitle, cardMeta);
    const arrow = document.createElement("span");
    arrow.className = "page-arrow";
    arrow.setAttribute("aria-hidden", "true");
    arrow.textContent = "›";
    button.append(thumb, copy, arrow);
    button.addEventListener("click", () => selectPage(scene.id));
    pageList.append(button);
  }
}

function paintSwatches(scene) {
  swatches.replaceChildren();
  for (const ink of config.device.palette) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "swatch";
    button.dataset.ink = ink.hex.toUpperCase();
    button.setAttribute("aria-label", `${ink.name} accent`);
    button.setAttribute("aria-pressed", String(scene.accent.toUpperCase() === ink.hex.toUpperCase()));
    button.disabled = ink.name === "Black" || ink.name === "White";
    if (button.disabled) button.title = `${ink.name} is reserved for text and paper`;
    button.addEventListener("click", () => {
      const current = activeScene();
      current.accent = ink.hex;
      paintSwatches(current);
      paintPages();
      requestRender();
    });
    swatches.append(button);
  }
}

function paintWidgets(scene) {
  widgetList.replaceChildren();
  const labels = [
    ["agenda", "Agenda"],
    ["calendar", "Calendar"],
    ["gallery", "Gallery"],
  ];
  for (const [id, label] of labels) {
    const wrapper = document.createElement("label");
    wrapper.className = "widget-option";
    const input = document.createElement("input");
    input.type = "checkbox";
    input.checked = scene.widgets.includes(id);
    input.disabled = scene.kind === "gallery" && id !== "gallery";
    if (input.disabled) wrapper.classList.add("disabled");
    input.setAttribute("aria-label", `${label} widget`);
    input.addEventListener("change", () => {
      const selected = activeScene();
      const next = new Set(selected.widgets);
      if (input.checked) next.add(id);
      else next.delete(id);
      if (next.size === 0) {
        input.checked = false;
        announce("Keep at least one widget on the page.");
        return;
      }
      selected.widgets = labels.map(([key]) => key).filter((key) => next.has(key));
      paintPages();
      requestRender();
    });
    const text = document.createElement("span");
    text.textContent = label;
    wrapper.append(input, text);
    widgetList.append(wrapper);
  }
}

function selectPage(id) {
  if (!scenes.some((scene) => scene.id === id)) return;
  activeId = id;
  syncEditor();
  requestRender();
  simPanel.hidden = true;
}

function syncEditor() {
  const scene = activeScene();
  if (!scene) return;
  titleInput.value = scene.title;
  $("#preview-title").textContent = scene.title;
  paintPages();
  paintSwatches(scene);
  paintWidgets(scene);
}

async function requestRender() {
  const version = ++renderVersion;
  const scene = structuredClone(activeScene());
  if (!scene || scene.title.trim() === "") {
    announce("Add a page title to render this frame.");
    return;
  }
  try {
    const response = await fetch("/api/render", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(scene),
    });
    if (!response.ok) {
      const problem = await response.json();
      throw new Error(problem.error || "The preview could not be rendered.");
    }
    const svg = await response.blob();
    if (version !== renderVersion) return;
    const nextURL = URL.createObjectURL(svg);
    const previousURL = imageURL;
    imageURL = nextURL;
    frame.onload = () => {
      if (previousURL) URL.revokeObjectURL(previousURL);
    };
    frame.onerror = () => announce("The preview image could not be opened.");
    frame.src = nextURL;
    frame.alt = `${scene.title}, an 800 by 480 E1002 six-color preview`;
    $("#preview-title").textContent = scene.title;
    $("#refresh-fact").textContent = `Seeed documents about 25–30 seconds typical; cold first refreshes can take much longer.`;
  } catch (error) {
    if (version === renderVersion) announce(error.message);
  }
}

function parseHex(hex) {
  const value = hex.replace("#", "");
  return [0, 2, 4].map((offset) => Number.parseInt(value.slice(offset, offset + 2), 16));
}

function quantizerPalette() {
  return config.device.palette.map((ink) => ({ ...ink, rgb: parseHex(ink.hex) }));
}

async function downloadFrame() {
  if (!imageURL || !frame.complete) {
    announce("Wait for the preview frame to finish rendering.");
    return;
  }
  try {
    const source = new Image();
    source.src = imageURL;
    await source.decode();
    const canvas = document.createElement("canvas");
    canvas.width = WIDTH;
    canvas.height = HEIGHT;
    const context = canvas.getContext("2d", { willReadFrequently: true });
    context.drawImage(source, 0, 0, WIDTH, HEIGHT);
    const pixels = context.getImageData(0, 0, WIDTH, HEIGHT);
    pixels.data.set(quantizeRGBA(pixels.data, WIDTH, HEIGHT, quantizerPalette()));
    context.putImageData(pixels, 0, 0);
    const blob = await new Promise((resolve, reject) => canvas.toBlob((result) => result ? resolve(result) : reject(new Error("PNG export failed.")), "image/png"));
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `paperdesk-${activeScene().id}-800x480.png`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
    announce("Downloaded an exact-size, six-color PNG.");
  } catch (error) {
    announce(error.message);
  }
}

async function runSetupSimulator() {
  try {
    const response = await fetch("/api/setup-simulation", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sceneId: activeId }),
    });
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || "Setup simulation failed.");
    const list = $("#sim-steps");
    list.replaceChildren();
    for (const step of result.steps) {
      const item = document.createElement("li");
      item.textContent = step;
      list.append(item);
    }
    simPanel.hidden = false;
    simPanel.scrollIntoView({ behavior: "smooth", block: "nearest" });
  } catch (error) {
    announce(error.message);
  }
}

function setActiveIndex(index) {
  const ids = config.rotation.pageIds;
  const next = ids[(index + ids.length) % ids.length];
  selectPage(next);
}

async function start() {
  try {
    const response = await fetch("/api/config", { cache: "no-store" });
    config = await response.json();
    scenes = structuredClone(config.scenes);
    $("#page-count").textContent = String(scenes.length).padStart(2, "0");
    $("#interval").value = String(config.rotation.intervalMinutes);
    const strip = $("#palette-strip");
    for (const ink of config.device.palette) {
      const chip = document.createElement("span");
      chip.className = "palette-chip";
      chip.dataset.ink = ink.hex.toUpperCase();
      chip.title = ink.name;
      strip.append(chip);
    }
    syncEditor();
    await requestRender();
  } catch (_error) {
    announce("PaperDesk could not load its local profile.");
  }
}

titleInput.addEventListener("input", () => {
  const scene = activeScene();
  scene.title = titleInput.value;
  paintPages();
  clearTimeout(titleInput.renderTimer);
  titleInput.renderTimer = setTimeout(requestRender, 180);
});

$("#download").addEventListener("click", downloadFrame);
$("#setup-open").addEventListener("click", runSetupSimulator);
$("#sim-close").addEventListener("click", () => { simPanel.hidden = true; });
$("#advance").addEventListener("click", () => {
  const ids = config.rotation.pageIds;
  setActiveIndex((ids.indexOf(activeId) + 1) % ids.length);
});
$("#interval").addEventListener("change", (event) => {
  const interval = Number(event.target.value);
  if (interval < config.rotation.minimumIntervalMinutes) {
    event.target.value = String(config.rotation.intervalMinutes);
    announce(`Page rotation cannot be faster than ${config.rotation.minimumIntervalMinutes} minutes.`);
    return;
  }
  config.rotation.intervalMinutes = interval;
  announce(`Rotation model set to every ${interval} minutes. Preview advances manually.`);
});

start();
