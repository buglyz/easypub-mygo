(function () {
  "use strict";

  var MAX_FILE_SIZE = 32 * 1024 * 1024;
  var PREVIEW_LIMIT = 80;

  var SAMPLE_BOOK_TITLE = "长安旧事";
  var SAMPLE_CHAPTER = {
    title: "第1章 秋雨入长安",
    paragraphs: [
      "深秋的细雨落了整整一夜，朱雀大街上的青石板泛着温润的微光。清晨时分，西市的灯笼尚未尽数熄灭，茶肆里已经飘出新焙团茶的香气。",
      "林砚收起油纸伞，站在旧书铺的木门前停顿了片刻。檐角垂落的雨珠接连砸在阶前石臼里，溅起一圈细碎的涟漪。",
      "案头摊着半卷尚未校完的刻本，墨色沉稳，行距疏朗。在左侧调整字号、行高、段前距或首行缩进时，这里会即时呈现成书版心。"
    ]
  };

  var ALIGN_MAP = {
    "0": "justify",
    "1": "left",
    "2": "center",
    "3": "right"
  };

  var fileInput = document.getElementById("file");
  var chooseBtn = document.getElementById("chooseBtn");
  var changeFileBtn = document.getElementById("changeFileBtn");
  var dropzone = document.getElementById("dropzone");
  var dropzoneBody = document.getElementById("dropzoneBody");
  var fileCard = document.getElementById("fileCard");
  var fileNameEl = document.getElementById("fileName");
  var fileMetaEl = document.getElementById("fileMeta");
  var resetBtn = document.getElementById("resetBtn");
  var themeToggleBtn = document.getElementById("themeToggleBtn");
  var themeColorMeta = document.getElementById("themeColorMeta");

  var titleInput = document.getElementById("title");
  var authorInput = document.getElementById("author");
  var chapterMode = document.getElementById("chapterMode");
  var fullRegField = document.getElementById("fullRegField");
  var fullReg = document.getElementById("fullReg");
  var splitCountField = document.getElementById("splitCountField");
  var splitCount = document.getElementById("splitCount");
  var encodingSelect = document.getElementById("encoding");
  var removeBlank = document.getElementById("removeBlank");
  var addSpace = document.getElementById("addSpace");
  var addSpaceCountField = document.getElementById("addSpaceCountField");
  var addSpaceCount = document.getElementById("addSpaceCount");
  var enableMobi = document.getElementById("enableMobi");

  var lineHeightInput = document.getElementById("lineHeight");
  var fontSizeInput = document.getElementById("fontSize");
  var marginTopInput = document.getElementById("marginTop");
  var indentInput = document.getElementById("indent");
  var textAlignSelect = document.getElementById("textAlign");
  var resetStyleBtn = document.getElementById("resetStyleBtn");

  var detectBtn = document.getElementById("detectBtn");
  var convertBtn = document.getElementById("convertBtn");
  var convertKbd = document.getElementById("convertKbd");
  var preview = document.getElementById("preview");
  var chapterCount = document.getElementById("chapterCount");

  var serviceStatusWrap = document.getElementById("serviceStatusWrap");
  var serviceState = document.getElementById("serviceState");
  var actionDot = document.getElementById("actionDot");
  var actionTitle = document.getElementById("actionTitle");
  var progress = document.getElementById("progress");

  var result = document.getElementById("result");
  var resultDot = document.getElementById("resultDot");
  var resultTitle = document.getElementById("resultTitle");
  var resultMeta = document.getElementById("resultMeta");
  var resultActions = document.getElementById("resultActions");

  var folioSheet = document.getElementById("folioSheet");
  var folioBookTitle = document.getElementById("folioBookTitle");
  var folioSourceTag = document.getElementById("folioSourceTag");
  var folioChapTitle = document.getElementById("folioChapTitle");
  var folioParas = document.getElementById("folioParas");
  var folioSpecSummary = document.getElementById("folioSpecSummary");
  var folioFootSpecs = document.getElementById("folioFootSpecs");
  var folioFormatTag = document.getElementById("folioFormatTag");

  var tabButtons = document.querySelectorAll(".seg-tab");
  var panelMeta = document.getElementById("panelMeta");
  var panelStyle = document.getElementById("panelStyle");

  var selectedFile = null;
  var detectedEncoding = "";
  var detectedCount = 0;
  var hasDetectedPreview = false;
  var currentSample = null;
  var dragDepth = 0;
  var busy = false;

  // ---- 主题管理（浅色 / 深色石墨双色）----
  function applyTheme(theme) {
    var next = theme === "dark" ? "dark" : "light";
    var label = next === "dark" ? "切换浅色模式" : "切换深色模式";
    document.documentElement.setAttribute("data-theme", next);
    if (themeColorMeta) {
      themeColorMeta.setAttribute("content", next === "dark" ? "#141415" : "#fafafa");
    }
    if (themeToggleBtn) {
      themeToggleBtn.title = label;
      themeToggleBtn.setAttribute("aria-label", label);
      themeToggleBtn.setAttribute("aria-pressed", next === "dark" ? "true" : "false");
    }
  }

  function initTheme() {
    var saved = "";
    try {
      saved = localStorage.getItem("easypub_theme") || "";
    } catch (err) { /* ignore */ }
    if (saved === "light" || saved === "dark") {
      applyTheme(saved);
      return;
    }
    var prefersDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
    applyTheme(prefersDark ? "dark" : "light");
  }

  if (themeToggleBtn) {
    themeToggleBtn.addEventListener("click", function () {
      var cur = document.documentElement.getAttribute("data-theme");
      var next = cur === "dark" ? "light" : "dark";
      applyTheme(next);
      try {
        localStorage.setItem("easypub_theme", next);
      } catch (err) { /* ignore */ }
    });
  }

  if (convertKbd && /Mac|iPhone|iPad/i.test(navigator.platform || "")) {
    convertKbd.textContent = "⌘E";
  }

  // ---- 令牌鉴权（服务端启用 -token 时）----
  var authToken = "";
  try {
    authToken = localStorage.getItem("easypub_token") || "";
  } catch (err) { /* ignore */ }
  var lastAction = null;
  var previousFocusEl = null;
  var tokenModal = document.getElementById("tokenModal");
  var tokenInput = document.getElementById("tokenInput");
  var tokenSubmit = document.getElementById("tokenSubmit");
  var tokenCancel = document.getElementById("tokenCancel");

  function withToken(url) {
    if (!authToken) return url;
    return url + (url.indexOf("?") >= 0 ? "&" : "?") + "token=" + encodeURIComponent(authToken);
  }

  function authFetch(url, options) {
    options = options || {};
    var headers = options.headers || {};
    if (authToken) headers["X-Auth-Token"] = authToken;
    options.headers = headers;
    return fetch(url, options);
  }

  function showTokenModal() {
    if (tokenModal.hidden) {
      previousFocusEl = document.activeElement;
    }
    tokenModal.hidden = false;
    tokenInput.value = "";
    tokenInput.focus();
  }

  function hideTokenModal(clearPendingAction) {
    tokenModal.hidden = true;
    if (clearPendingAction) {
      lastAction = null;
    }
    if (previousFocusEl && typeof previousFocusEl.focus === "function") {
      try { previousFocusEl.focus(); } catch (err) { /* ignore */ }
    }
    previousFocusEl = null;
  }

  tokenSubmit.addEventListener("click", function () {
    var value = tokenInput.value.trim();
    if (!value) return;
    authToken = value;
    try {
      localStorage.setItem("easypub_token", authToken);
    } catch (err) { /* ignore */ }
    var pending = lastAction;
    hideTokenModal(true);
    setServiceState("令牌已保存", "ready");
    if (pending === "convert") convertBook();
    else if (pending === "detect") detectChapters();
  });

  tokenCancel.addEventListener("click", function () {
    hideTokenModal(true);
  });

  tokenInput.addEventListener("keydown", function (event) {
    if (event.key === "Enter") tokenSubmit.click();
  });

  // 令牌弹窗全局 Escape 关闭与焦点陷阱（aria-modal="true"）
  document.addEventListener("keydown", function (event) {
    if (tokenModal.hidden) return;
    if (event.key === "Escape") {
      event.preventDefault();
      hideTokenModal(true);
      return;
    }
    if (event.key === "Tab") {
      var focusables = [tokenInput, tokenCancel, tokenSubmit];
      var idx = focusables.indexOf(document.activeElement);
      if (event.shiftKey) {
        event.preventDefault();
        focusables[idx <= 0 ? focusables.length - 1 : idx - 1].focus();
      } else {
        event.preventDefault();
        focusables[idx < 0 || idx >= focusables.length - 1 ? 0 : idx + 1].focus();
      }
    }
  });

  // ---- 分区切换（元数据与分章 / 正文排版，支持 roving tabindex 与方向键）----
  function activateTab(target, moveFocus) {
    tabButtons.forEach(function (b) {
      var active = b.getAttribute("data-tab") === target;
      b.classList.toggle("is-active", active);
      b.setAttribute("aria-selected", active ? "true" : "false");
      b.setAttribute("tabindex", active ? "0" : "-1");
      if (active && moveFocus) {
        b.focus();
      }
    });
    panelMeta.hidden = target !== "meta";
    panelStyle.hidden = target !== "style";
  }

  tabButtons.forEach(function (btn, index) {
    btn.addEventListener("click", function () {
      activateTab(btn.getAttribute("data-tab"), false);
    });
    btn.addEventListener("keydown", function (event) {
      var nextIdx = -1;
      if (event.key === "ArrowRight") nextIdx = (index + 1) % tabButtons.length;
      else if (event.key === "ArrowLeft") nextIdx = (index - 1 + tabButtons.length) % tabButtons.length;
      else if (event.key === "Home") nextIdx = 0;
      else if (event.key === "End") nextIdx = tabButtons.length - 1;
      if (nextIdx >= 0) {
        event.preventDefault();
        activateTab(tabButtons[nextIdx].getAttribute("data-tab"), true);
      }
    });
  });

  // ---- 工具与状态函数 ----
  function formatSize(bytes) {
    if (bytes < 1024) return bytes + " B";
    if (bytes < 1048576) return (bytes / 1024).toFixed(1) + " KB";
    return (bytes / 1048576).toFixed(1) + " MB";
  }

  function clampNumber(val, min, max, fallback) {
    var n = Number(val);
    if (!isFinite(n)) return fallback;
    if (n < min) return min;
    if (n > max) return max;
    return n;
  }

  function stripExt(name) {
    return name.replace(/\.(txt|utf8|utf-8|gbk)$/i, "");
  }

  function setServiceState(text, tone) {
    serviceState.textContent = text;
    serviceStatusWrap.setAttribute("data-tone", tone || "ready");
  }

  function setActionStatus(title, desc, tone) {
    actionTitle.textContent = title;
    progress.textContent = desc;
    actionDot.setAttribute("data-tone", tone || "muted");
  }

  function refreshFileMeta() {
    if (!selectedFile) return;
    var parts = [formatSize(selectedFile.size)];
    if (detectedEncoding) parts.push(detectedEncoding);
    if (detectedCount > 0) parts.push(detectedCount + " 章");
    fileMetaEl.textContent = parts.join(" · ");
  }

  // ---- 实时版心预览渲染（严格使用 CSSOM 变量，符合 CSP style-src 'self'）----
  function renderFolioContent() {
    var sample = currentSample || SAMPLE_CHAPTER;
    var customTitle = titleInput.value.trim();
    var fallbackTitle = selectedFile ? stripExt(selectedFile.name) : SAMPLE_BOOK_TITLE;
    folioBookTitle.textContent = customTitle || fallbackTitle;
    folioSourceTag.textContent = currentSample
      ? (detectedEncoding ? "首章预览 · " + detectedEncoding : "首章预览")
      : "样章预览";
    folioChapTitle.textContent = sample.title || "首章正文";

    folioParas.textContent = "";
    (sample.paragraphs || []).forEach(function (text) {
      var p = document.createElement("p");
      p.className = "folio-para";
      p.textContent = text;
      folioParas.appendChild(p);
    });
  }

  function syncFolioTypography() {
    var lh = clampNumber(lineHeightInput.value, 100, 300, 120);
    var fs = clampNumber(fontSizeInput.value, 50, 300, 100);
    var mt = clampNumber(marginTopInput.value, 0, 50, 5);
    var ind = clampNumber(indentInput.value, 0, 4, 0);
    var align = ALIGN_MAP[textAlignSelect.value] || "justify";
    var fontPx = Math.max(12, Math.min(24, Math.round(15 * fs / 100)));

    folioSheet.style.setProperty("--folio-font-px", fontPx + "px");
    folioSheet.style.setProperty("--folio-lh", (lh / 100).toFixed(2));
    folioSheet.style.setProperty("--folio-mt", mt + "px");
    folioSheet.style.setProperty("--folio-indent", ind > 0 ? ind.toFixed(1) + "em" : "0em");
    folioSheet.style.setProperty("--folio-align", align);

    folioSpecSummary.textContent = "字号 " + fs + "% · 行高 " + lh + "%";
    folioFootSpecs.textContent =
      "字号 " + fs + "% · 行高 " + lh + "% · 段距 " + mt + "px · 缩进 " + ind.toFixed(1) + "em";
    folioFormatTag.textContent = enableMobi.checked ? "EPUB 2.0 + MOBI6" : "EPUB 2.0";
  }

  // ---- 目录预览与结果渲染 ----
  function showPreviewMessage(message, mode) {
    preview.textContent = "";
    if (mode === "loading") {
      var row = document.createElement("div");
      row.className = "loading-row";
      var sp = document.createElement("span");
      sp.className = "spinner";
      sp.setAttribute("aria-hidden", "true");
      var span = document.createElement("span");
      span.textContent = message;
      row.appendChild(sp);
      row.appendChild(span);
      preview.appendChild(row);
      return;
    }
    var node = document.createElement("div");
    node.className = mode === "error" ? "error-banner" : "empty-state";
    node.textContent = message;
    preview.appendChild(node);
  }

  function clearResult() {
    result.hidden = true;
    result.classList.remove("is-error");
    resultDot.setAttribute("data-tone", "ok");
    resultActions.textContent = "";
    resultTitle.textContent = "电子书已就绪";
    resultMeta.textContent = "-";
  }

  function clearPreview() {
    detectedEncoding = "";
    detectedCount = 0;
    hasDetectedPreview = false;
    currentSample = null;
    chapterCount.textContent = "0 章";
    refreshFileMeta();
    renderFolioContent();
    showPreviewMessage(
      selectedFile
        ? "点击右上角「识别章节」查看目录与首章实时版心"
        : "选择 TXT 文件后点击「识别章节」查看目录结构",
      "empty"
    );
  }

  function markPreviewStale() {
    if (!selectedFile || busy) return;
    if (hasDetectedPreview) {
      setActionStatus("分章参数已变更", "建议重新识别章节后再导出", "busy");
    }
  }

  function setError(message) {
    setServiceState("需要处理", "error");
    setActionStatus("操作未完成", message, "error");
  }

  function setBusy(value, message) {
    busy = value;
    detectBtn.disabled = value || !selectedFile;
    convertBtn.disabled = value || !selectedFile;
    resetBtn.disabled = value;
    chooseBtn.disabled = value;
    if (changeFileBtn) changeFileBtn.disabled = value;
    titleInput.disabled = value;
    authorInput.disabled = value;
    chapterMode.disabled = value;
    fullReg.disabled = value || chapterMode.value !== "custom";
    splitCount.disabled = value;
    encodingSelect.disabled = value;
    addSpace.disabled = value;
    addSpaceCount.disabled = value;
    removeBlank.disabled = value;
    enableMobi.disabled = value;
    lineHeightInput.disabled = value;
    fontSizeInput.disabled = value;
    marginTopInput.disabled = value;
    indentInput.disabled = value;
    textAlignSelect.disabled = value;
    if (resetStyleBtn) resetStyleBtn.disabled = value;
    if (message) {
      setActionStatus("处理中", message, "busy");
    }
  }

  function setFile(file) {
    if (!file) return;
    var lowerName = file.name.toLowerCase();
    var validExtension = [".txt", ".utf8", ".gbk", ".utf-8"].some(function (ext) {
      return lowerName.endsWith(ext);
    });
    if (!validExtension && file.type !== "text/plain") {
      setError("请选择 .txt / .utf8 / .gbk 文本文件");
      return;
    }
    if (file.size > MAX_FILE_SIZE) {
      setError("文件超过 32 MB 限制，请先拆分文本");
      return;
    }

    selectedFile = file;
    dropzone.classList.add("has-file");
    dropzoneBody.hidden = true;
    fileCard.hidden = false;
    fileNameEl.textContent = file.name;
    detectBtn.disabled = false;
    convertBtn.disabled = false;
    setServiceState("文件已载入", "ready");
    setActionStatus("文件已就绪", "可识别章节或直接导出 EPUB", "ok");
    clearPreview();
    clearResult();
  }

  function buildFormData() {
    var mode = chapterMode.value;
    var form = new FormData();
    form.append("file", selectedFile);
    form.append("title", titleInput.value.trim());
    form.append("author", authorInput.value.trim());

    if (mode === "whole") {
      form.append("splitMode", "2");
      form.append("autoMark", "false");
      form.append("fullReg", "");
      form.append("splitCount", "0");
    } else if (mode === "count") {
      form.append("splitMode", "1");
      form.append("autoMark", "false");
      form.append("fullReg", "");
      form.append("splitCount", String(splitCount.value || "10000"));
    } else if (mode === "custom") {
      form.append("splitMode", "0");
      form.append("autoMark", "false");
      form.append("fullReg", fullReg.value.trim());
      form.append("splitCount", "0");
    } else {
      form.append("splitMode", "0");
      form.append("autoMark", "true");
      form.append("fullReg", "");
      form.append("splitCount", "0");
    }

    form.append("removeBlank", removeBlank.checked ? "true" : "false");
    form.append("addSpace", addSpace.checked ? "true" : "false");
    form.append("addSpaceCount", addSpace.checked ? String(addSpaceCount.value || "1") : "0");
    form.append("encoding", encodingSelect.value);
    form.append("lineHeight", lineHeightInput.value);
    form.append("fontSize", fontSizeInput.value);
    form.append("marginTop", marginTopInput.value);
    form.append("textAlign", textAlignSelect.value);
    form.append("indent", indentInput.value);
    form.append("enableMobi", enableMobi.checked ? "true" : "false");
    return form;
  }

  function handleResponse(response) {
    return response.text().then(function (text) {
      var data = {};
      try {
        data = text ? JSON.parse(text) : {};
      } catch (err) {
        throw new Error("服务器返回了无法识别的响应");
      }
      if (!response.ok) {
        if (response.status === 401) {
          showTokenModal();
          var authErr = new Error("需要访问令牌，请输入后重试");
          authErr.isAuth = true;
          throw authErr;
        }
        throw new Error(data.error || ("请求失败（HTTP " + response.status + "）"));
      }
      return data;
    });
  }

  function renderPreview(data) {
    preview.textContent = "";
    detectedEncoding = data.encoding || "";
    detectedCount = data.count || 0;
    hasDetectedPreview = true;
    chapterCount.textContent = detectedCount + " 章" + (detectedEncoding ? " · " + detectedEncoding : "");
    refreshFileMeta();

    if (data.sample && Array.isArray(data.sample.paragraphs) && data.sample.paragraphs.length > 0) {
      currentSample = data.sample;
      renderFolioContent();
    }

    if (data.lossy) {
      var warn = document.createElement("div");
      warn.className = "warn-banner";
      warn.textContent =
        "编码识别为 " + (data.encoding || "-") +
        "，存在无法解码字节（已替换）。可在「文本编码」中手动指定后重新识别。";
      preview.appendChild(warn);
    }

    var titles = Array.isArray(data.titles) ? data.titles : [];
    if (titles.length === 0 && detectedCount > 0) {
      var wholeMsg = document.createElement("div");
      wholeMsg.className = "empty-state";
      wholeMsg.textContent = "整本将合并为 " + detectedCount + " 章（无独立分章目录）";
      preview.appendChild(wholeMsg);
      return;
    }

    var list = document.createElement("ul");
    list.className = "toc-list";
    titles.slice(0, PREVIEW_LIMIT).forEach(function (chapterTitle, idx) {
      if (!chapterTitle) return;
      var li = document.createElement("li");
      li.className = "toc-row";
      var t = document.createElement("span");
      t.className = "toc-row-title";
      t.textContent = chapterTitle;
      var n = document.createElement("span");
      n.className = "toc-row-idx mono";
      n.textContent = String(idx + 1);
      li.appendChild(t);
      li.appendChild(n);
      list.appendChild(li);
    });
    if (titles.length > PREVIEW_LIMIT) {
      var more = document.createElement("li");
      more.className = "toc-row-more mono";
      more.textContent = "其余 " + (titles.length - PREVIEW_LIMIT) + " 章已省略";
      list.appendChild(more);
    }
    preview.appendChild(list);
  }

  function createDownloadButton(label, tag, url, secondary, downloadName) {
    var link = document.createElement("a");
    link.href = withToken(url);
    link.className = secondary ? "download-btn secondary" : "download-btn";
    link.setAttribute("download", downloadName || "");

    var left = document.createElement("span");
    left.className = "download-btn-left";
    var name = document.createElement("span");
    name.className = "download-btn-name";
    name.textContent = label;
    left.appendChild(name);

    var badge = document.createElement("span");
    badge.className = "download-btn-tag mono";
    badge.textContent = tag;

    link.appendChild(left);
    link.appendChild(badge);
    return link;
  }

  function renderResult(data) {
    result.hidden = false;
    result.classList.remove("is-error");
    resultDot.setAttribute("data-tone", "ok");
    var epubLabel = data.epubName || "电子书.epub";
    resultTitle.textContent = epubLabel + " 已生成";
    resultMeta.textContent = (data.chapters || 0) + " 章 · 编码 " + (data.encoding || "-") + " · 保留 24 小时";
    resultActions.textContent = "";

    if (data.lossy) {
      var lossyWarn = document.createElement("div");
      lossyWarn.className = "warn-banner";
      lossyWarn.textContent =
        "源文件存在无法解码的字节（已用替换符代替），可在「文本编码」中手动指定编码后重新转换。";
      resultActions.appendChild(lossyWarn);
    }
    if (data.warning) {
      var warn = document.createElement("div");
      warn.className = "warn-banner";
      warn.textContent = data.warning;
      resultActions.appendChild(warn);
    }
    if (data.download) {
      resultActions.appendChild(
        createDownloadButton("下载 EPUB", epubLabel, data.download, false, data.epubName || "")
      );
    }
    if (data.mobi) {
      var mobiURL = data.mobiDownload || (
        "/api/download/" + encodeURIComponent(data.mobi) +
        (data.mobiName ? "?name=" + encodeURIComponent(data.mobiName) : "")
      );
      resultActions.appendChild(
        createDownloadButton("下载 MOBI", data.mobiName || "MOBI", mobiURL, true, data.mobiName || "")
      );
    }
    setServiceState("转换完成", "done");
  }

  function renderConvertError(message) {
    result.hidden = false;
    result.classList.add("is-error");
    resultDot.setAttribute("data-tone", "error");
    resultTitle.textContent = "未能生成电子书";
    resultMeta.textContent = "请检查文件或分章参数后重试";
    resultActions.textContent = "";
    var errBox = document.createElement("div");
    errBox.className = "error-banner";
    errBox.textContent = message;
    resultActions.appendChild(errBox);
  }

  // ---- API 调用 ----
  function validateSplitInputs(showInPreview) {
    if (chapterMode.value === "custom" && !fullReg.value.trim()) {
      setError("自定义正则不能为空");
      if (showInPreview) showPreviewMessage("请先填写章节正则", "error");
      return false;
    }
    if (chapterMode.value === "count") {
      var count = parseInt(splitCount.value, 10);
      if (!count || count < 100) {
        setError("按字数分章时每章字数至少为 100");
        if (showInPreview) showPreviewMessage("请填写有效的每章字数（≥ 100）", "error");
        return false;
      }
    }
    return true;
  }

  function detectChapters() {
    if (!selectedFile || busy) return;
    if (!validateSplitInputs(true)) return;

    setBusy(true, "正在读取文本并识别章节...");
    setServiceState("正在识别", "busy");
    showPreviewMessage("正在识别章节...", "loading");
    lastAction = "detect";

    authFetch("/api/detect", { method: "POST", body: buildFormData() })
      .then(handleResponse)
      .then(function (data) {
        lastAction = null;
        renderPreview(data);
        setServiceState("识别完成", "ready");
        setActionStatus("章节已确认", "共 " + (data.count || 0) + " 章，可随时导出 EPUB", "ok");
      })
      .catch(function (err) {
        if (!err.isAuth) lastAction = null;
        showPreviewMessage(err.message, "error");
        setError("章节识别失败：" + err.message);
      })
      .then(function () {
        setBusy(false);
        updateChapterMode();
      });
  }

  function convertBook() {
    if (!selectedFile || busy) return;
    if (!validateSplitInputs(false)) return;

    setBusy(true, "正在生成 EPUB...");
    setServiceState("正在转换", "busy");
    clearResult();
    lastAction = "convert";

    authFetch("/api/convert", { method: "POST", body: buildFormData() })
      .then(handleResponse)
      .then(function (data) {
        lastAction = null;
        renderResult(data);
        setActionStatus("转换完成", "可在右侧下载生成的电子书", "ok");
      })
      .catch(function (err) {
        if (!err.isAuth) lastAction = null;
        setServiceState("转换失败", "error");
        setActionStatus("转换未完成", err.message, "error");
        renderConvertError(err.message);
      })
      .then(function () {
        setBusy(false);
        updateChapterMode();
      });
  }

  function updateChapterMode() {
    var mode = chapterMode.value;
    var isCustom = mode === "custom";
    var isCount = mode === "count";

    fullRegField.hidden = !isCustom;
    splitCountField.hidden = !isCount;
    fullReg.disabled = busy || !isCustom;
  }

  function updateAddSpace() {
    addSpaceCountField.hidden = !addSpace.checked;
  }

  function resetStyle() {
    lineHeightInput.value = "120";
    fontSizeInput.value = "100";
    marginTopInput.value = "5";
    indentInput.value = "0";
    textAlignSelect.value = "0";
    syncFolioTypography();
  }

  function resetAll() {
    if (busy) return;
    selectedFile = null;
    fileInput.value = "";
    dropzone.classList.remove("has-file", "dragover");
    dropzoneBody.hidden = false;
    fileCard.hidden = true;
    fileNameEl.textContent = "-";
    fileMetaEl.textContent = "-";
    titleInput.value = "";
    authorInput.value = "";
    chapterMode.value = "auto";
    encodingSelect.value = "";
    fullReg.value = "";
    splitCount.value = "10000";
    removeBlank.checked = true;
    addSpace.checked = false;
    addSpaceCount.value = "1";
    enableMobi.checked = false;
    resetStyle();
    updateChapterMode();
    updateAddSpace();
    clearPreview();
    clearResult();
    detectBtn.disabled = true;
    convertBtn.disabled = true;
    setServiceState("服务就绪", "ready");
    setActionStatus("准备开始", "请选择本地 TXT 文件", "muted");
  }

  // ---- 事件绑定 ----
  function openFilePicker(event) {
    if (event) event.stopPropagation();
    if (!busy) fileInput.click();
  }

  dropzone.addEventListener("click", function (event) {
    if (busy || selectedFile) return;
    if (event.target.closest("button")) return;
    fileInput.click();
  });
  chooseBtn.addEventListener("click", openFilePicker);
  if (changeFileBtn) changeFileBtn.addEventListener("click", openFilePicker);

  dropzone.addEventListener("dragenter", function (event) {
    event.preventDefault();
    dragDepth += 1;
    dropzone.classList.add("dragover");
  });
  dropzone.addEventListener("dragover", function (event) {
    event.preventDefault();
  });
  dropzone.addEventListener("dragleave", function (event) {
    event.preventDefault();
    dragDepth -= 1;
    if (dragDepth <= 0) {
      dragDepth = 0;
      dropzone.classList.remove("dragover");
    }
  });
  dropzone.addEventListener("drop", function (event) {
    event.preventDefault();
    dragDepth = 0;
    dropzone.classList.remove("dragover");
    if (busy) return;
    if (event.dataTransfer.files.length) setFile(event.dataTransfer.files[0]);
  });
  fileInput.addEventListener("change", function () {
    if (fileInput.files.length) {
      var picked = fileInput.files[0];
      fileInput.value = "";
      setFile(picked);
    }
  });

  titleInput.addEventListener("input", renderFolioContent);
  lineHeightInput.addEventListener("input", syncFolioTypography);
  fontSizeInput.addEventListener("input", syncFolioTypography);
  marginTopInput.addEventListener("input", syncFolioTypography);
  indentInput.addEventListener("input", syncFolioTypography);
  textAlignSelect.addEventListener("change", syncFolioTypography);
  enableMobi.addEventListener("change", syncFolioTypography);
  if (resetStyleBtn) resetStyleBtn.addEventListener("click", resetStyle);

  chapterMode.addEventListener("change", function () {
    updateChapterMode();
    markPreviewStale();
  });
  encodingSelect.addEventListener("change", markPreviewStale);
  fullReg.addEventListener("input", markPreviewStale);
  splitCount.addEventListener("input", markPreviewStale);
  removeBlank.addEventListener("change", markPreviewStale);
  addSpace.addEventListener("change", function () {
    updateAddSpace();
    markPreviewStale();
  });
  addSpaceCount.addEventListener("input", markPreviewStale);

  detectBtn.addEventListener("click", detectChapters);
  convertBtn.addEventListener("click", convertBook);
  resetBtn.addEventListener("click", resetAll);

  // 全局快捷键 Ctrl+E / Cmd+E 触发转换
  document.addEventListener("keydown", function (event) {
    if ((event.ctrlKey || event.metaKey) && (event.key === "e" || event.key === "E")) {
      if (!tokenModal.hidden) return;
      event.preventDefault();
      if (selectedFile && !busy) {
        convertBook();
      }
    }
  });

  // 初始化
  initTheme();
  updateChapterMode();
  updateAddSpace();
  renderFolioContent();
  syncFolioTypography();
  clearPreview();

  // 启动时轻量探测鉴权状态
  authFetch("/api/auth")
    .then(function (resp) {
      if (resp.status === 401) {
        showTokenModal();
      }
    })
    .catch(function () { /* ignore */ });
})();
