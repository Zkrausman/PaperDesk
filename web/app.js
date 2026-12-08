import { HEIGHT, WIDTH, quantizeRGBA } from "/quantize.mjs";

import { pageAtElapsed } from "/rotation.mjs";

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
let workspace;
let dirty = false;
let saving = false;
let rotationTimer;
let anchor = 0;
let anchorIndex = 0;
let frameReady = false;
function changed() { dirty = true; frameReady = false; $("#save-status").textContent = "Unsaved changes"; }
function markSettingsChanged() { dirty = true; $("#save-status").textContent = "Unsaved changes"; }
function setRotationRunning(running) {
  clearInterval(rotationTimer); rotationTimer = undefined;
  $("#rotation-toggle").textContent = running ? "Pause" : "Start";
  $("#rotation-toggle").disabled = !config.rotation.enabled;
  if (!running || !config.rotation.enabled) return;
  anchor = performance.now(); anchorIndex = config.rotation.pageIds.indexOf(activeId);
  rotationTimer = setInterval(() => {
    const id = pageAtElapsed(config.rotation, Math.max(0, performance.now()-anchor), anchorIndex);
    if (id !== activeId) selectPage(id, false);
  }, 1000);
}
function restartRotation() { if (rotationTimer !== undefined) setRotationRunning(true); }
function paintLayout(scene) {
  const slots = $("#layout-slots"); slots.replaceChildren();
  $("#template").value = scene.template || "";
  $("#template").disabled = scene.kind !== "agenda";
  slots.dataset.layout = scene.template || "original"; slots.dataset.count = String(scene.widgets.length);
  if (scene.kind !== "agenda") { slots.textContent = "Full-page postcards"; return; }
  const names = {agenda:"Agenda", calendar:"Calendar", gallery:"Gallery"};
  function move(from,to) {
    if (from === to || from < 0 || to < 0 || from >= scene.widgets.length || to >= scene.widgets.length) return;
    const [widget] = scene.widgets.splice(from,1); scene.widgets.splice(to,0,widget);
    if (!scene.template) scene.template = "classic";
    changed(); paintLayout(scene); requestRender();
  }
  scene.widgets.forEach((widget,index) => {
    const row = document.createElement("div"); row.className="layout-slot"; row.draggable=true;
    row.addEventListener("dragstart",e=>{e.dataTransfer.setData("text/plain",String(index));});
    row.addEventListener("dragover",e=>e.preventDefault());
    row.addEventListener("drop",e=>{e.preventDefault(); const raw=e.dataTransfer.getData("text/plain"); if (/^[0-2]$/.test(raw)) move(Number(raw),index);});
    const label=document.createElement("span"); label.textContent=`${index+1}. ${names[widget]}`; row.append(label);
    const controls=document.createElement("span");
    for (const [direction,glyph] of [[-1,"↑"],[1,"↓"]]) {const button=document.createElement("button"); button.type="button"; button.textContent=glyph; button.disabled=index+direction<0 || index+direction>=scene.widgets.length; button.setAttribute("aria-label",`Move ${names[widget]} ${direction<0?"earlier":"later"}`); button.addEventListener("click",()=>move(index,index+direction)); controls.append(button);}
    row.append(controls);slots.append(row);
  });
}
async function saveWorkspace() {
  if (saving || !workspace) return;
  const doc={...workspace,scenes:structuredClone(scenes),rotation:structuredClone(config.rotation)};
  saving=true; $("#save-workspace").disabled=true;
  try {
    const response=await fetch("/api/workspace",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify(doc)});
    const result=await response.json(); if (!response.ok) throw new Error(result.error);
    workspace=result;
    dirty=JSON.stringify(scenes)!==JSON.stringify(doc.scenes)||JSON.stringify(config.rotation)!==JSON.stringify(doc.rotation);
    $("#save-status").textContent=dirty?"Unsaved changes":"Saved locally";
  } catch(error) { $("#save-status").textContent="Save failed"; announce(error.message); }
  finally {saving=false;$("#save-workspace").disabled=false;}
}
function addPage(kind) {
  if (scenes.length>=8) { announce("A workspace supports up to eight pages."); return; }
  let n=1; while(scenes.some(s=>s.id===`${kind}-${n}`)) n++;
  const id=`${kind}-${n}`; const page={id,kind,title:kind==="agenda"?"New dashboard":"New gallery",accent:"#39769B",widgets:kind==="agenda"?["agenda","calendar","gallery"]:["gallery"]};
  if (kind==="agenda") page.template="classic";
  scenes.push(page); config.rotation.pageIds.push(id); changed(); selectPage(id); paintPages();
}
function removePage() {
  if (scenes.length<=1) {announce("Keep at least one page.");return;}
  scenes=scenes.filter(s=>s.id!==activeId); config.rotation.pageIds=config.rotation.pageIds.filter(id=>id!==activeId); changed(); selectPage(config.rotation.pageIds[0]);
}
function movePage(direction) {
  const ids=config.rotation.pageIds; const index=ids.indexOf(activeId), next=index+direction;
  if(next<0||next>=ids.length)return;
  [ids[index],ids[next]]=[ids[next],ids[index]]; markSettingsChanged(); paintPages(); restartRotation();
}
window.addEventListener("beforeunload",event=>{if(dirty){event.preventDefault();event.returnValue="";}});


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
  $("#page-count").textContent = String(scenes.length).padStart(2,"0");
  for (const id of config.rotation.pageIds) {
    const scene=scenes.find(s=>s.id===id);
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
      changed();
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
    input.disabled = scene.kind === "gallery";
    if (input.disabled) wrapper.classList.add("disabled");
    input.setAttribute("aria-label", `${label} widget`);
    input.addEventListener("change", () => {
      const selected = activeScene();
      const next = new Set(selected.widgets);
      if (input.checked) next.add(id);
      else next.delete(id);
      if (next.size === 0) {
        input.checked = true;
        announce("Keep at least one widget on the page.");
        return;
      }
      selected.widgets = [...next];
      changed(); paintLayout(selected);
      paintPages();
      requestRender();
    });
    const text = document.createElement("span");
    text.textContent = label;
    wrapper.append(input, text);
    widgetList.append(wrapper);
  }
}

function selectPage(id, reset = true) {
  if (!scenes.some((scene) => scene.id === id)) return;
  activeId = id;
  syncEditor();
  requestRender();
  simPanel.hidden = true;
  if(reset) restartRotation();
}

function syncEditor() {
  const scene = activeScene();
  if (!scene) return;
  titleInput.value = scene.title;
  $("#preview-title").textContent = scene.title;
  paintPages();
  paintSwatches(scene);
  paintWidgets(scene);
  paintLayout(scene);
}

async function requestRender() {
  const version = ++renderVersion;
  frameReady=false;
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
      if(version===renderVersion) frameReady=true;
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
  if (!imageURL || !frameReady || !frame.complete) {
    announce("Wait for the preview frame to finish rendering.");
    return;
  }
  try {
    const pageId=activeId;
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
    link.download = `paperdesk-${pageId}-800x480.png`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
    announce("Downloaded an exact-size, six-color PNG.");
  } catch (error) {
    announce(error.message);
  }
}

async function runSetupSimulator() {
  if (!workspace) return;
  try {
    const response = await fetch("/api/setup-simulation", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sceneId: activeId, scene: activeScene() }),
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
    if (!response.ok) throw new Error("Device profile unavailable");
    config = await response.json();
    const saved=await fetch("/api/workspace",{cache:"no-store"});
    if(!saved.ok) throw new Error("Workspace unavailable");
    workspace=await saved.json();
    scenes=structuredClone(workspace.scenes); config.rotation=structuredClone(workspace.rotation);
    activeId=config.rotation.pageIds[0];
    $("#save-status").textContent=workspace.revision?"Saved locally":"Default workspace · save to keep";
    $("#rotation-enabled").checked=config.rotation.enabled;
    setRotationRunning(config.rotation.enabled);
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
  if (!scene) return;
  scene.title = titleInput.value;
  changed();
  ++renderVersion;
  paintPages();
  clearTimeout(titleInput.renderTimer);
  titleInput.renderTimer = setTimeout(requestRender, 180);
});

$("#download").addEventListener("click", downloadFrame);
$("#setup-open").addEventListener("click", runSetupSimulator);
$("#sim-close").addEventListener("click", () => { simPanel.hidden = true; });
$("#advance").addEventListener("click", () => {
  if (!workspace) return;
  const ids = config.rotation.pageIds;
  setActiveIndex((ids.indexOf(activeId) + 1) % ids.length);
});
$("#interval").addEventListener("change", (event) => {
  const interval = Number(event.target.value);
  if (!workspace) return;
  if (!Number.isInteger(interval) || interval < config.rotation.minimumIntervalMinutes || interval > 1440) {
    event.target.value = String(config.rotation.intervalMinutes);
    announce(`Choose a whole number of minutes from ${config.rotation.minimumIntervalMinutes} through 1440.`);
    return;
  }
  config.rotation.intervalMinutes = interval;
  markSettingsChanged(); restartRotation();
  announce(`Rotation model set to every ${interval} minutes. Preview follows the rotation setting.`);
});

$("#save-workspace").addEventListener("click",saveWorkspace);
$("#new-agenda").addEventListener("click",()=>{if(workspace)addPage("agenda");});
$("#new-gallery").addEventListener("click",()=>{if(workspace)addPage("gallery");});
$("#delete-page").addEventListener("click",()=>{if(workspace)removePage();});
$("#move-page-up").addEventListener("click",()=>{if(workspace)movePage(-1);});
$("#move-page-down").addEventListener("click",()=>{if(workspace)movePage(1);});
$("#template").addEventListener("change",e=>{if(!workspace)return; const scene=activeScene(); scene.template=e.target.value; changed(); paintLayout(scene); requestRender();});
$("#rotation-enabled").addEventListener("change",e=>{if(!workspace)return; config.rotation.enabled=e.target.checked; markSettingsChanged(); setRotationRunning(config.rotation.enabled);});
$("#rotation-toggle").addEventListener("click",()=>{if(workspace)setRotationRunning(rotationTimer===undefined);});
start();
