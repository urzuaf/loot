(() => {
  "use strict";

  const ORIGINAL_ID = "__original__";

  const state = {
    allPresets: [],
    filteredPresets: [],
    selectedID: ORIGINAL_ID,
    showOriginal: false,
    photoFile: null,
    photoWidth: 0,
    photoHeight: 0,
    lutCache: new Map(), // id -> { size: number, data: Float32Array }
    activeLutID: null,
    activeLutSize: 0,
  };

  // DOM elements
  const appNameEl = document.getElementById("appName");
  const appVersionEl = document.getElementById("appVersion");
  const syncBtn = document.getElementById("syncBtn");
  const photoInput = document.getElementById("photoInput");
  const exportBtn = document.getElementById("exportBtn");
  const searchInput = document.getElementById("searchInput");
  const presetListEl = document.getElementById("presetList");
  const statusBarEl = document.getElementById("statusBar");
  const dropZone = document.getElementById("dropZone");
  const emptyStateEl = document.getElementById("emptyState");
  const canvas = document.getElementById("glCanvas");
  const overlayBadgeEl = document.getElementById("overlayBadge");
  const viewportBarEl = document.getElementById("viewportBar");
  const photoMetaEl = document.getElementById("photoMeta");

  // --- WebGL2 Renderer ---

  const gl = canvas.getContext("webgl2", {
    antialias: false,
    preserveDrawingBuffer: false,
    premultipliedAlpha: false,
  });

  if (!gl) {
    setStatus("WebGL2 is not supported in this browser.");
    return;
  }

  const vertexShaderSrc = `#version 300 es
    in vec2 a_pos;
    in vec2 a_texCoord;
    out vec2 v_texCoord;
    void main() {
      v_texCoord = a_texCoord;
      gl_Position = vec4(a_pos, 0.0, 1.0);
    }
  `;

  const fragmentShaderSrc = `#version 300 es
    precision highp float;
    precision highp sampler3D;

    uniform sampler2D u_image;
    uniform sampler3D u_lut;
    uniform float u_lutSize;
    uniform int u_useLut;

    in vec2 v_texCoord;
    out vec4 outColor;

    void main() {
      vec4 src = texture(u_image, v_texCoord);
      if (u_useLut == 0) {
        outColor = src;
        return;
      }
      float scale = (u_lutSize - 1.0) / u_lutSize;
      float offset = 0.5 / u_lutSize;
      vec3 coord = clamp(src.rgb, 0.0, 1.0) * scale + offset;
      vec3 graded = texture(u_lut, coord).rgb;
      outColor = vec4(graded, src.a);
    }
  `;

  function compileShader(type, source) {
    const shader = gl.createShader(type);
    gl.shaderSource(shader, source);
    gl.compileShader(shader);
    if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
      const log = gl.getShaderInfoLog(shader);
      gl.deleteShader(shader);
      throw new Error("Shader compile error: " + log);
    }
    return shader;
  }

  function createProgram(vsSrc, fsSrc) {
    const vs = compileShader(gl.VERTEX_SHADER, vsSrc);
    const fs = compileShader(gl.FRAGMENT_SHADER, fsSrc);
    const program = gl.createProgram();
    gl.attachShader(program, vs);
    gl.attachShader(program, fs);
    gl.linkProgram(program);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
      const log = gl.getProgramInfoLog(program);
      gl.deleteProgram(program);
      throw new Error("Program link error: " + log);
    }
    return program;
  }

  const program = createProgram(vertexShaderSrc, fragmentShaderSrc);
  const vao = gl.createVertexArray();
  gl.bindVertexArray(vao);

  // Fullscreen quad: x, y, u, v (v=0 is top of image, v=1 is bottom)
  const quadData = new Float32Array([
    -1, -1, 0, 1,
     1, -1, 1, 1,
    -1,  1, 0, 0,
    -1,  1, 0, 0,
     1, -1, 1, 1,
     1,  1, 1, 0,
  ]);
  const vbo = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, vbo);
  gl.bufferData(gl.ARRAY_BUFFER, quadData, gl.STATIC_DRAW);

  const aPosLoc = gl.getAttribLocation(program, "a_pos");
  gl.enableVertexAttribArray(aPosLoc);
  gl.vertexAttribPointer(aPosLoc, 2, gl.FLOAT, false, 16, 0);

  const aTexLoc = gl.getAttribLocation(program, "a_texCoord");
  gl.enableVertexAttribArray(aTexLoc);
  gl.vertexAttribPointer(aTexLoc, 2, gl.FLOAT, false, 16, 8);

  const uImageLoc = gl.getUniformLocation(program, "u_image");
  const uLutLoc = gl.getUniformLocation(program, "u_lut");
  const uLutSizeLoc = gl.getUniformLocation(program, "u_lutSize");
  const uUseLutLoc = gl.getUniformLocation(program, "u_useLut");

  const imageTex = gl.createTexture();
  gl.activeTexture(gl.TEXTURE0);
  gl.bindTexture(gl.TEXTURE_2D, imageTex);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);

  const lutTex = gl.createTexture();
  gl.activeTexture(gl.TEXTURE1);
  gl.bindTexture(gl.TEXTURE_3D, lutTex);
  gl.texParameteri(gl.TEXTURE_3D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_3D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_3D, gl.TEXTURE_WRAP_R, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_3D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_3D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);

  function uploadImageToGPU(bitmap) {
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    gl.viewport(0, 0, bitmap.width, bitmap.height);

    gl.activeTexture(gl.TEXTURE0);
    gl.bindTexture(gl.TEXTURE_2D, imageTex);
    gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, false);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, bitmap);
  }

  function uploadLUTToGPU(lut) {
    gl.activeTexture(gl.TEXTURE1);
    gl.bindTexture(gl.TEXTURE_3D, lutTex);
    gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, false);
    gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
    gl.texImage3D(
      gl.TEXTURE_3D,
      0,
      gl.RGBA16F,
      lut.size,
      lut.size,
      lut.size,
      0,
      gl.RGBA,
      gl.FLOAT,
      lut.data
    );
  }

  function render() {
    if (!state.photoFile) return;

    const useLut = !state.showOriginal && state.selectedID !== ORIGINAL_ID && state.activeLutSize > 0;

    gl.useProgram(program);
    gl.bindVertexArray(vao);
    gl.uniform1i(uImageLoc, 0);
    gl.uniform1i(uLutLoc, 1);
    gl.uniform1f(uLutSizeLoc, state.activeLutSize);
    gl.uniform1i(uUseLutLoc, useLut ? 1 : 0);

    gl.drawArrays(gl.TRIANGLES, 0, 6);
  }

  // --- .cube Parser ---

  function parseDotCube(text) {
    const lines = text.split(/\r?\n/);
    let size = 0;
    let data = null;
    let idx = 0;

    for (let i = 0; i < lines.length; i++) {
      const line = lines[i].trim();
      if (!line || line.startsWith("#")) continue;

      if (line.startsWith("LUT_3D_SIZE")) {
        size = parseInt(line.split(/\s+/)[1], 10);
        data = new Float32Array(size * size * size * 4);
        continue;
      }
      if (
        line.startsWith("TITLE") ||
        line.startsWith("DOMAIN_MIN") ||
        line.startsWith("DOMAIN_MAX")
      ) {
        continue;
      }

      if (!data) continue;
      const parts = line.split(/\s+/);
      if (parts.length < 3) continue;

      data[idx++] = parseFloat(parts[0]);
      data[idx++] = parseFloat(parts[1]);
      data[idx++] = parseFloat(parts[2]);
      data[idx++] = 1.0;
    }

    if (!size || !data || idx !== size * size * size * 4) {
      throw new Error("Invalid .cube file");
    }
    return { size, data };
  }

  // --- Data & Selection ---

  function setStatus(msg) {
    statusBarEl.textContent = msg;
  }

  function updateExportButton() {
    exportBtn.disabled = !state.photoFile || state.selectedID === ORIGINAL_ID;
  }

  function buildVisibleList() {
    const query = searchInput.value.trim().toLowerCase();
    const original = { id: ORIGINAL_ID, name: "Original (No preset)", rel_path: "" };
    const matched = state.allPresets.filter((p) => {
      if (!query) return true;
      return (
        p.name.toLowerCase().includes(query) ||
        p.rel_path.toLowerCase().includes(query)
      );
    });
    state.filteredPresets = [original, ...matched];
    renderPresetList();
  }

  function renderPresetList() {
    presetListEl.innerHTML = "";
    for (const item of state.filteredPresets) {
      const li = document.createElement("li");
      li.className = "preset-item" + (item.id === state.selectedID ? " active" : "");
      li.dataset.id = item.id;
      li.setAttribute("role", "option");
      li.setAttribute("aria-selected", item.id === state.selectedID ? "true" : "false");

      const nameSpan = document.createElement("span");
      nameSpan.className = "preset-item-name";
      nameSpan.textContent = item.name;
      li.appendChild(nameSpan);

      if (item.rel_path) {
        const pathSpan = document.createElement("span");
        pathSpan.className = "preset-item-path";
        pathSpan.textContent = item.rel_path;
        li.appendChild(pathSpan);
      }

      li.addEventListener("click", () => selectPreset(item.id));
      presetListEl.appendChild(li);
    }
  }

  async function selectPreset(id) {
    state.selectedID = id;
    renderPresetList();
    updateExportButton();

    const activeEl = presetListEl.querySelector(".preset-item.active");
    if (activeEl) {
      activeEl.scrollIntoView({ block: "nearest" });
    }

    if (id === ORIGINAL_ID) {
      state.activeLutID = null;
      render();
      setStatus("Showing Original");
      return;
    }

    try {
      let lut = state.lutCache.get(id);
      if (!lut) {
        setStatus("Loading LUT...");
        const resp = await fetch("/api/lut/" + encodeURIComponent(id));
        if (!resp.ok) throw new Error("HTTP " + resp.status);
        const text = await resp.text();
        lut = parseDotCube(text);
        state.lutCache.set(id, lut);
      }

      // Guard against stale async completion when navigating fast.
      if (state.selectedID !== id) return;

      if (state.activeLutID !== id) {
        uploadLUTToGPU(lut);
        state.activeLutID = id;
        state.activeLutSize = lut.size;
      }

      render();
      const preset = state.allPresets.find((p) => p.id === id);
      setStatus(preset ? preset.name : "Preset applied");
    } catch (err) {
      setStatus("Failed to load LUT: " + err.message);
    }
  }

  function stepSelection(delta) {
    if (state.filteredPresets.length === 0) return;
    let idx = state.filteredPresets.findIndex((p) => p.id === state.selectedID);
    if (idx === -1) idx = 0;
    const next = Math.max(0, Math.min(state.filteredPresets.length - 1, idx + delta));
    if (next !== idx) {
      selectPreset(state.filteredPresets[next].id);
    }
  }

  async function loadPhoto(file) {
    if (!file || !file.type.startsWith("image/")) {
      setStatus("Please choose a valid image file.");
      return;
    }

    try {
      const bitmap = await createImageBitmap(file);
      state.photoFile = file;
      state.photoWidth = bitmap.width;
      state.photoHeight = bitmap.height;

      uploadImageToGPU(bitmap);
      bitmap.close();

      emptyStateEl.hidden = true;
      canvas.hidden = false;
      viewportBarEl.hidden = false;
      photoMetaEl.textContent = `${file.name} (${state.photoWidth} × ${state.photoHeight})`;

      updateExportButton();
      render();
      setStatus(`Loaded ${file.name}`);
    } catch (err) {
      setStatus("Failed to decode image: " + err.message);
    }
  }

  async function fetchPresets() {
    setStatus("Loading presets...");
    const resp = await fetch("/api/presets");
    if (!resp.ok) throw new Error("HTTP " + resp.status);
    const data = await resp.json();

    appNameEl.textContent = data.app_name || "hpa";
    appVersionEl.textContent = data.app_version ? `v${data.app_version}` : "";
    state.allPresets = data.presets || [];
    buildVisibleList();
    setStatus(`${state.allPresets.length} presets ready`);
  }

  async function syncPresets() {
    syncBtn.disabled = true;
    setStatus("Syncing presets...");
    try {
      const resp = await fetch("/api/sync", { method: "POST" });
      if (!resp.ok) throw new Error("HTTP " + resp.status);
      const data = await resp.json();

      state.lutCache.clear();
      state.activeLutID = null;
      state.allPresets = data.presets || [];

      const stillExists = state.allPresets.some((p) => p.id === state.selectedID);
      if (!stillExists) {
        state.selectedID = ORIGINAL_ID;
      }

      buildVisibleList();
      if (state.selectedID !== ORIGINAL_ID) {
        await selectPreset(state.selectedID);
      } else {
        render();
      }
      setStatus(`Synced: ${data.generated} new, ${data.cached} cached, ${data.removed} removed`);
    } catch (err) {
      setStatus("Sync error: " + err.message);
    } finally {
      syncBtn.disabled = false;
    }
  }

  async function exportPhoto() {
    if (!state.photoFile || state.selectedID === ORIGINAL_ID) return;

    exportBtn.disabled = true;
    setStatus("Exporting with ffmpeg...");
    try {
      const form = new FormData();
      form.append("image", state.photoFile);
      form.append("preset_id", state.selectedID);

      const resp = await fetch("/api/export", {
        method: "POST",
        body: form,
      });
      if (!resp.ok) {
        const msg = await resp.text();
        throw new Error(msg || "HTTP " + resp.status);
      }

      const blob = await resp.blob();
      const disp = resp.headers.get("Content-Disposition") || "";
      const match = disp.match(/filename="([^"]+)"/);
      const filename = match ? match[1] : "export.jpg";

      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);

      setStatus(`Exported ${filename}`);
    } catch (err) {
      setStatus("Export failed: " + err.message);
    } finally {
      updateExportButton();
    }
  }

  // --- Events ---

  photoInput.addEventListener("change", (e) => {
    if (e.target.files && e.target.files[0]) {
      loadPhoto(e.target.files[0]);
      e.target.value = "";
    }
  });

  syncBtn.addEventListener("click", syncPresets);
  exportBtn.addEventListener("click", exportPhoto);
  searchInput.addEventListener("input", buildVisibleList);

  dropZone.addEventListener("dragover", (e) => {
    e.preventDefault();
    dropZone.classList.add("drag-over");
  });

  dropZone.addEventListener("dragleave", () => {
    dropZone.classList.remove("drag-over");
  });

  dropZone.addEventListener("drop", (e) => {
    e.preventDefault();
    dropZone.classList.remove("drag-over");
    if (e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0]) {
      loadPhoto(e.dataTransfer.files[0]);
    }
  });

  window.addEventListener("keydown", (e) => {
    const inSearch = document.activeElement === searchInput;

    if (e.key === "ArrowDown") {
      e.preventDefault();
      stepSelection(1);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      stepSelection(-1);
    } else if (e.code === "Space" && !inSearch && state.photoFile) {
      e.preventDefault();
      if (!state.showOriginal) {
        state.showOriginal = true;
        overlayBadgeEl.textContent = "Original";
        overlayBadgeEl.hidden = false;
        render();
      }
    }
  });

  window.addEventListener("keyup", (e) => {
    if (e.code === "Space" && state.showOriginal) {
      state.showOriginal = false;
      overlayBadgeEl.hidden = true;
      render();
    }
  });

  // --- Boot ---

  fetchPresets().catch((err) => setStatus("Failed to load presets: " + err.message));
})();
