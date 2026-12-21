/*! Traction Analytics SDK — Analytics, Identity/Groups, Feature Flags Pro, Experiments, Self-Hosted Replay, Error Tracking & Surveys */
(function (win, doc) {
  "use strict";
  if (win.traction && win.traction.__loaded) return;

  var state = {
    apiKey: "",
    host: "",
    useShortPaths: false,
    persistence: "cookieless",
    autocapture: false,
    streamFlags: false,
    optedOut: false,
    distinctId: "",
    anonId: "",
    userProps: {},
    superProps: {},
    groups: {},
    sessionId: "",
    flags: {},
    flagsReady: false,
    flagDetails: {},
    flagListeners: [],
    sseSource: null,
    exposedFlags: {},
    sdkConfig: {},
    replayEnabled: false,
    replayStarted: false,
    replayBuffer: [],
    replaySnapshot: [],
    replayHasErrors: false,
    sessionHasError: false,
    replayTimer: null,
    consoleHooked: false,
    networkHooked: false,
    queue: [],
    flushTimer: null,
    lastUrl: "",
    release: "",
    surveysLoaded: false,
    surveys: [],
    surveyShown: false,
    started: false
  };

  function endpointFor(kind) {
    if (state.useShortPaths) {
      if (kind === "batch") return "/e";
      if (kind === "flags") return "/f";
      if (kind === "replay") return "/r";
    }
    if (kind === "batch") return "/ingest/batch";
    if (kind === "flags") return "/ingest/flags";
    if (kind === "flags_stream") return "/ingest/flags/stream";
    if (kind === "error") return "/ingest/error";
    if (kind === "surveys") return "/ingest/surveys";
    if (kind === "survey") return "/ingest/survey";
    if (kind === "rrweb") return state.useShortPaths ? "/r.js" : "/rrweb.js";
    return "/ingest/replay";
  }

  function randomId(prefix) {
    var arr = new Uint8Array(10);
    if (win.crypto && win.crypto.getRandomValues) {
      win.crypto.getRandomValues(arr);
    } else {
      for (var i = 0; i < arr.length; i++) arr[i] = Math.floor(Math.random() * 256);
    }
    var hex = "";
    for (var j = 0; j < arr.length; j++) hex += ("0" + arr[j].toString(16)).slice(-2);
    return prefix + "_" + hex;
  }

  function getSessionId() {
    if (state.sessionId) return state.sessionId;
    try {
      var existing = win.sessionStorage.getItem("__traction_sid");
      if (existing) {
        state.sessionId = existing;
        return existing;
      }
      state.sessionId = randomId("ses");
      win.sessionStorage.setItem("__traction_sid", state.sessionId);
    } catch (_) {
      state.sessionId = randomId("ses");
    }
    return state.sessionId;
  }

  function getAnonId() {
    if (state.anonId) return state.anonId;
    if (state.persistence !== "localStorage") return "";
    try {
      var saved = win.localStorage.getItem("__traction_aid");
      if (saved) {
        state.anonId = saved;
        return saved;
      }
      state.anonId = randomId("anon");
      win.localStorage.setItem("__traction_aid", state.anonId);
      return state.anonId;
    } catch (_) {
      return "";
    }
  }

  function activeDistinctId() {
    return state.distinctId || getAnonId() || "";
  }

  function loadOptOut() {
    try {
      state.optedOut = win.localStorage.getItem("__traction_opt_out") === "1";
    } catch (_) {}
  }

  function optOutCapturing() {
    state.optedOut = true;
    state.queue = [];
    state.replayBuffer = [];
    try { win.localStorage.setItem("__traction_opt_out", "1"); } catch (_) {}
  }

  function optInCapturing() {
    state.optedOut = false;
    try { win.localStorage.removeItem("__traction_opt_out"); } catch (_) {}
  }

  function hasOptedOutCapturing() {
    return !!state.optedOut;
  }

  function register(props) {
    if (!props || typeof props !== "object") return;
    for (var k in props) {
      if (Object.prototype.hasOwnProperty.call(props, k)) state.superProps[k] = props[k];
    }
  }

  function unregister(key) {
    if (key && Object.prototype.hasOwnProperty.call(state.superProps, key)) {
      delete state.superProps[key];
    }
  }

  function parseUtms(urlStr) {
    try {
      var u = new URL(urlStr);
      return {
        utm_source: u.searchParams.get("utm_source") || "",
        utm_medium: u.searchParams.get("utm_medium") || "",
        utm_campaign: u.searchParams.get("utm_campaign") || ""
      };
    } catch (_) {
      return { utm_source: "", utm_medium: "", utm_campaign: "" };
    }
  }

  function sendPayload(endpoint, bodyObj, useBeacon) {
    if (!state.apiKey || !state.host || state.optedOut) return;
    var url = state.host + endpoint;
    var json = JSON.stringify(bodyObj);

    if (useBeacon && navigator.sendBeacon) {
      try {
        var blob = new Blob([json], { type: "text/plain;charset=UTF-8" });
        if (navigator.sendBeacon(url, blob)) return;
      } catch (_) {}
    }

    try {
      fetch(url, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Traction-Key": state.apiKey
        },
        body: json,
        keepalive: true,
        credentials: "omit"
      }).catch(function () {});
    } catch (_) {}
  }

  function flush(useBeacon) {
    if (state.flushTimer) {
      clearTimeout(state.flushTimer);
      state.flushTimer = null;
    }
    if (state.queue.length === 0 || state.optedOut) return;
    var events = state.queue.splice(0, state.queue.length);
    sendPayload(endpointFor("batch"), { api_key: state.apiKey, events: events }, !!useBeacon);
  }

  function scheduleFlush() {
    if (state.queue.length >= 10) {
      flush(false);
      return;
    }
    if (!state.flushTimer) {
      state.flushTimer = setTimeout(function () {
        flush(false);
      }, 1000);
    }
  }

  // Merge super properties and active groups into every captured event.
  function enrichProps(properties) {
    var out = {};
    for (var sk in state.superProps) {
      if (Object.prototype.hasOwnProperty.call(state.superProps, sk)) out[sk] = state.superProps[sk];
    }
    if (properties && typeof properties === "object") {
      for (var k in properties) {
        if (Object.prototype.hasOwnProperty.call(properties, k)) out[k] = properties[k];
      }
    }
    var keys = Object.keys(state.groups);
    if (keys.length && !out.$groups) {
      var groups = {};
      for (var i = 0; i < keys.length; i++) groups[keys[i]] = state.groups[keys[i]].group_key;
      out.$groups = groups;
    }
    return out;
  }

  function capture(eventName, properties) {
    if (!eventName || !state.apiKey || state.optedOut) return;
    var href = win.location.href;
    var utms = parseUtms(href);
    state.queue.push({
      event: String(eventName),
      distinct_id: activeDistinctId(),
      session_id: getSessionId(),
      url: href,
      pathname: win.location.pathname || "/",
      referrer: doc.referrer || "",
      utm_source: utms.utm_source,
      utm_medium: utms.utm_medium,
      utm_campaign: utms.utm_campaign,
      properties: enrichProps(properties),
      timestamp: new Date().toISOString()
    });
    scheduleFlush();
    if (!state.surveyShown && state.surveys.length) {
      maybeShowSurvey(String(eventName));
    }
  }

  function trackPageview() {
    var href = win.location.href;
    if (href === state.lastUrl) return;
    state.lastUrl = href;
    capture("$pageview", {
      $title: doc.title || "",
      $viewport_width: win.innerWidth || 0,
      $viewport_height: win.innerHeight || 0
    });
  }

  function saveFlagsCache() {
    try {
      win.localStorage.setItem("__traction_flags", JSON.stringify({ flags: state.flags, details: state.flagDetails }));
    } catch (_) {}
  }

  function loadFlagsCache() {
    try {
      var raw = win.localStorage.getItem("__traction_flags");
      if (!raw) return;
      var parsed = JSON.parse(raw);
      if (parsed && parsed.flags) state.flags = parsed.flags;
      if (parsed && parsed.details) state.flagDetails = parsed.details;
    } catch (_) {}
  }

  function notifyFlagListeners() {
    for (var i = 0; i < state.flagListeners.length; i++) {
      try { state.flagListeners[i](getFlags(), state.flagDetails); } catch (_) {}
    }
  }

  function onFeatureFlags(cb) {
    if (typeof cb !== "function") return function () {};
    state.flagListeners.push(cb);
    if (state.flagsReady) {
      try { cb(getFlags(), state.flagDetails); } catch (_) {}
    }
    return function () {
      state.flagListeners = state.flagListeners.filter(function (fn) { return fn !== cb; });
    };
  }

  function recordExposure(flagKey, resp, version, reason) {
    var key = getSessionId() + "|" + flagKey + "|" + String(resp) + "|" + (reason || "");
    if (state.exposedFlags[key]) return;
    state.exposedFlags[key] = true;
    capture("$feature_flag_called", {
      $feature_flag: flagKey,
      $feature_flag_response: resp,
      $feature_flag_version: version || 0,
      $feature_flag_reason: reason
    });
  }

  function activeFlagSnapshot() {
    var snap = {};
    for (var k in state.flagDetails) {
      if (Object.prototype.hasOwnProperty.call(state.flagDetails, k)) {
        snap[k] = state.flagDetails[k].variant || state.flagDetails[k].value;
      }
    }
    return snap;
  }

  function connectFlagStream() {
    if (!state.streamFlags || state.sseSource || typeof win.EventSource !== "function") return;
    try {
      var url = state.host + endpointFor("flags_stream") + "?key=" + encodeURIComponent(state.apiKey);
      var es = new win.EventSource(url);
      es.addEventListener("flag_update", function () {
        reloadFlags();
      });
      state.sseSource = es;
    } catch (_) {}
  }

  function reloadFlags() {
    if (!state.apiKey || !state.host) return Promise.resolve({});
    return fetch(state.host + endpointFor("flags"), {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Traction-Key": state.apiKey
      },
      body: JSON.stringify({
        public_write_key: state.apiKey,
        distinct_id: activeDistinctId(),
        properties: state.userProps,
        groups: state.groups
      }),
      credentials: "omit"
    })
      .then(function (res) { return res.ok ? res.json() : null; })
      .then(function (data) {
        if (!data) return state.flags;
        state.flags = data.flags || {};
        state.flagDetails = data.flag_details || {};
        state.flagsReady = true;
        saveFlagsCache();
        if (data.sdk_config) {
          state.sdkConfig = data.sdk_config;
          if (data.sdk_config.persistence_mode === "localStorage") state.persistence = "localStorage";
          if (data.sdk_config.autocapture && !state.autocapture) {
            state.autocapture = true;
            hookAutocapture();
          }
          if (data.sdk_config.capture_console) hookConsole();
          if (data.sdk_config.capture_network) hookNetwork();
        }
        if (data.replay_enabled && !state.replayStarted) {
          state.replayEnabled = true;
          startReplay();
        }
        if (!state.surveysLoaded) {
          state.surveysLoaded = true;
          loadSurveys();
        }
        notifyFlagListeners();
        return state.flags;
      })
      .catch(function () { return state.flags; });
  }

  function identify(distinctId, props) {
    if (setIdentity(distinctId, props)) reloadFlags();
  }

  function setIdentity(distinctId, props) {
    if (!distinctId || state.optedOut) return false;
    var prevAnon = state.anonId || (state.persistence === "localStorage" ? getAnonId() : "");
    var merged = {};
    if (props && typeof props === "object") {
      for (var k in props) {
        if (Object.prototype.hasOwnProperty.call(props, k)) {
          state.userProps[k] = props[k];
          merged[k] = props[k];
        }
      }
    }
    if (prevAnon && prevAnon !== String(distinctId)) {
      merged.$anon_distinct_id = prevAnon;
    }
    state.distinctId = String(distinctId);
    capture("$identify", merged);
    return true;
  }

  function reset() {
    state.distinctId = "";
    state.anonId = "";
    state.userProps = {};
    state.superProps = {};
    state.groups = {};
    state.exposedFlags = {};
    state.flags = {};
    state.flagDetails = {};
    state.sessionId = randomId("ses");
    state.sessionHasError = false;
    state.replayHasErrors = false;
    state.surveyShown = false;
    try { win.sessionStorage.setItem("__traction_sid", state.sessionId); } catch (_) {}
    try { win.localStorage.removeItem("__traction_flags"); } catch (_) {}
    if (state.persistence === "localStorage") {
      state.anonId = randomId("anon");
      try { win.localStorage.setItem("__traction_aid", state.anonId); } catch (_) {}
    }
    notifyFlagListeners();
    reloadFlags();
  }

  function alias(newAlias) {
    if (!newAlias || state.optedOut) return;
    capture("$create_alias", { alias: String(newAlias) });
  }

  function group(groupType, groupKey, traits) {
    if (!groupType || !groupKey || state.optedOut) return;
    var gt = String(groupType).toLowerCase();
    var gk = String(groupKey);
    var props = { group_key: gk };
    if (traits && typeof traits === "object") {
      for (var k in traits) {
        if (Object.prototype.hasOwnProperty.call(traits, k)) props[k] = traits[k];
      }
    }
    state.groups[gt] = props;
    capture("$groupidentify", { $group_type: gt, $group_key: gk, $group_set: props });
    reloadFlags();
  }

  function isFeatureEnabled(flagKey, defaultValue) {
    var detail = state.flagDetails[flagKey];
    if (detail) {
      recordExposure(flagKey, detail.variant || detail.enabled, detail.version, detail.reason);
      return !!detail.enabled;
    }
    if (Object.prototype.hasOwnProperty.call(state.flags, flagKey)) {
      var v = !!state.flags[flagKey];
      recordExposure(flagKey, v, 0);
      return v;
    }
    return !!defaultValue;
  }

  function getFeatureFlag(flagKey, defaultValue) {
    var detail = state.flagDetails[flagKey];
    if (detail) {
      var out = detail.value !== undefined && detail.value !== null ? detail.value : detail.variant;
      recordExposure(flagKey, detail.variant || out, detail.version, detail.reason);
      return out;
    }
    if (Object.prototype.hasOwnProperty.call(state.flags, flagKey)) {
      recordExposure(flagKey, state.flags[flagKey], 0);
      return state.flags[flagKey];
    }
    return defaultValue;
  }

  function getFeatureFlagPayload(flagKey) {
    var detail = state.flagDetails[flagKey];
    return detail ? detail.payload : undefined;
  }

  function getFlags() {
    var out = {};
    for (var k in state.flags) {
      if (Object.prototype.hasOwnProperty.call(state.flags, k)) out[k] = state.flags[k];
    }
    return out;
  }

  // --- Structured Error Tracking ---
  function parseStackFrames(stack) {
    if (!stack || typeof stack !== "string") return [];
    var lines = stack.split("\n");
    var frames = [];
    for (var i = 0; i < lines.length && frames.length < 30; i++) {
      var ln = lines[i];
      var m = ln.match(/^\s*at\s+(?:async\s+)?(.+?)\s+\((.+?):(\d+):(\d+)\)\s*$/);
      if (m) {
        frames.push({ function: m[1], filename: m[2].split(/[?#]/)[0], line: parseInt(m[3], 10), col: parseInt(m[4], 10) });
        continue;
      }
      m = ln.match(/^\s*at\s+(?:async\s+)?(.+?):(\d+):(\d+)\s*$/);
      if (m) {
        frames.push({ function: "", filename: m[1].split(/[?#]/)[0], line: parseInt(m[2], 10), col: parseInt(m[3], 10) });
        continue;
      }
      m = ln.match(/^\s*(.*?)@(.+?):(\d+):(\d+)\s*$/);
      if (m) {
        frames.push({ function: m[1] || "", filename: m[2].split(/[?#]/)[0], line: parseInt(m[3], 10), col: parseInt(m[4], 10) });
      }
    }
    return frames;
  }

  function captureException(err, context) {
    if (!err || !state.apiKey || state.optedOut) return;
    var msg = typeof err === "string" ? err : (err.message || String(err));
    var errType = (err && err.name) ? err.name : "Error";
    var stack = (err && err.stack) ? String(err.stack) : "";
    sendPayload(endpointFor("error"), {
      api_key: state.apiKey,
      type: errType,
      message: msg,
      stack_trace: stack,
      frames: parseStackFrames(stack),
      distinct_id: activeDistinctId(),
      session_id: getSessionId(),
      url: win.location.href,
      release: state.release,
      active_flags: activeFlagSnapshot(),
      context: context || {}
    }, false);
    state.replayHasErrors = true;
    state.sessionHasError = true;
    if (state.sdkConfig.replay_errors_only && state.replayBuffer.length) {
      flushReplay(true);
    }
  }

  function hookErrors() {
    win.addEventListener("error", function (ev) {
      state.replayHasErrors = true;
      state.sessionHasError = true;
      if (ev && (ev.error || ev.message)) {
        captureException(ev.error || { name: "Error", message: ev.message, stack: (ev.filename || "") + ":" + (ev.lineno || 0) }, { source: "window.onerror" });
      }
    });
    win.addEventListener("unhandledrejection", function (ev) {
      state.replayHasErrors = true;
      state.sessionHasError = true;
      if (ev && ev.reason) {
        captureException(ev.reason, { source: "unhandledrejection" });
      }
    });
  }

  // --- Optional Autocapture (clicks, never sensitive input values) ---
  var autocaptureHooked = false;
  function hookAutocapture() {
    if (autocaptureHooked) return;
    autocaptureHooked = true;
    doc.addEventListener("click", function (ev) {
      var el = ev.target;
      if (!el || !el.closest) return;
      if (el.closest("[data-traction-ignore]")) return;
      var target = el.closest("a,button,[role='button'],[data-cta]") || el;
      var tag = (target.tagName || "").toLowerCase();
      if (tag === "input" || tag === "textarea" || tag === "select") return;
      var txt = (target.innerText || "").trim().slice(0, 80);
      capture("$autocapture", {
        $event_type: "click",
        $tag: tag,
        $text: txt,
        $el_id: target.id || "",
        $href: target.getAttribute ? (target.getAttribute("href") || "") : ""
      });
    }, true);
  }

  // --- Console & Network Capture into Replay Stream ---
  function pushReplayEvent(event) {
    if (state.optedOut) return;
    if (event.type === 4 || event.type === 2) {
      if (event.type === 4) state.replaySnapshot = [event];
      else state.replaySnapshot.push(event);
    }
    state.replayBuffer.push(event);
    if (state.sdkConfig.replay_errors_only && !state.sessionHasError) {
      // Retain full snapshot + most recent 200 incremental events until an error occurs.
      if (state.replayBuffer.length > 220) {
        var tail = state.replayBuffer.slice(-160);
        state.replayBuffer = state.replaySnapshot.concat(tail);
      }
      return;
    }
    if (state.replayBuffer.length >= 60) flushReplay(false);
  }

  function safeFormatArg(arg) {
    try {
      if (arg === null) return "null";
      if (arg === undefined) return "undefined";
      if (typeof arg === "string") return arg;
      if (arg instanceof Error) return (arg.name || "Error") + ": " + arg.message;
      return JSON.stringify(arg);
    } catch (_) {
      return String(arg);
    }
  }

  function hookConsole() {
    if (state.consoleHooked || !win.console) return;
    state.consoleHooked = true;
    var inHook = false;
    ["log", "warn", "error"].forEach(function (level) {
      var orig = win.console[level];
      if (typeof orig !== "function") return;
      win.console[level] = function () {
        if (!inHook && state.replayStarted) {
          inHook = true;
          try {
            var parts = [];
            for (var i = 0; i < arguments.length; i++) parts.push(safeFormatArg(arguments[i]));
            pushReplayEvent({
              type: 5,
              data: { tag: "traction:console", payload: { level: level, message: parts.join(" ").slice(0, 600) } },
              timestamp: Date.now()
            });
          } catch (_) {}
          inHook = false;
        }
        return orig.apply(this, arguments);
      };
    });
  }

  function hookNetwork() {
    if (state.networkHooked) return;
    state.networkHooked = true;
    var ignorePrefix = state.host || "";

    if (typeof win.fetch === "function") {
      var origFetch = win.fetch;
      win.fetch = function (input, init) {
        var reqUrl = typeof input === "string" ? input : (input && input.url ? input.url : "");
        var method = (init && init.method) || (input && input.method) || "GET";
        if (!state.replayStarted || (ignorePrefix && reqUrl.indexOf(ignorePrefix) === 0)) {
          return origFetch.apply(this, arguments);
        }
        var started = Date.now();
        return origFetch.apply(this, arguments).then(function (resp) {
          pushReplayEvent({
            type: 5,
            data: { tag: "traction:network", payload: { method: String(method).toUpperCase(), url: reqUrl.slice(0, 300), status: resp.status, duration_ms: Date.now() - started } },
            timestamp: started
          });
          return resp;
        }, function (err) {
          pushReplayEvent({
            type: 5,
            data: { tag: "traction:network", payload: { method: String(method).toUpperCase(), url: reqUrl.slice(0, 300), status: 0, duration_ms: Date.now() - started, error: err ? String(err.message || err).slice(0, 120) : "network error" } },
            timestamp: started
          });
          throw err;
        });
      };
    }

    if (win.XMLHttpRequest && win.XMLHttpRequest.prototype) {
      var origOpen = win.XMLHttpRequest.prototype.open;
      var origSend = win.XMLHttpRequest.prototype.send;
      win.XMLHttpRequest.prototype.open = function (method, url) {
        this.__tractionNet = { method: String(method || "GET").toUpperCase(), url: String(url || "") };
        return origOpen.apply(this, arguments);
      };
      win.XMLHttpRequest.prototype.send = function () {
        var meta = this.__tractionNet;
        if (meta && state.replayStarted && !(ignorePrefix && meta.url.indexOf(ignorePrefix) === 0)) {
          var started = Date.now();
          var xhr = this;
          xhr.addEventListener("loadend", function () {
            pushReplayEvent({
              type: 5,
              data: { tag: "traction:network", payload: { method: meta.method, url: meta.url.slice(0, 300), status: xhr.status, duration_ms: Date.now() - started } },
              timestamp: started
            });
          });
        }
        return origSend.apply(this, arguments);
      };
    }
  }

  // --- Self-Hosted Session Replay (rrweb + gzip) ---
  function flushReplay(force) {
    if (state.replayBuffer.length === 0 || !state.apiKey || state.optedOut) return;
    if (state.sdkConfig.replay_errors_only && !state.sessionHasError && !force) return;
    var chunk = state.replayBuffer.splice(0, state.replayBuffer.length);
    var payload = JSON.stringify({
      api_key: state.apiKey,
      session_id: getSessionId(),
      distinct_id: activeDistinctId(),
      has_errors: state.replayHasErrors || state.sessionHasError,
      events: chunk
    });
    state.replayHasErrors = false;
    var url = state.host + endpointFor("replay") + "?key=" + encodeURIComponent(state.apiKey);

    if (typeof CompressionStream === "function") {
      try {
        var stream = new Blob([payload]).stream().pipeThrough(new CompressionStream("gzip"));
        new Response(stream).blob().then(function (gzBlob) {
          return fetch(url, {
            method: "POST",
            headers: { "Content-Type": "application/json", "Content-Encoding": "gzip", "X-Traction-Key": state.apiKey },
            body: gzBlob, keepalive: true, credentials: "omit"
          });
        }).catch(function () {});
        return;
      } catch (_) {}
    }

    fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Traction-Key": state.apiKey },
      body: payload, keepalive: true, credentials: "omit"
    }).catch(function () {});
  }

  function startReplay() {
    if (state.replayStarted || state.optedOut) return;
    var sampleRate = state.sdkConfig.replay_sample_rate;
    if (typeof sampleRate === "number" && sampleRate < 1 && Math.random() > sampleRate) return;
    state.replayStarted = true;

    function beginRecord() {
      if (!win.rrweb || typeof win.rrweb.record !== "function") return;
      var opts = {
        emit: pushReplayEvent,
        maskAllInputs: true,
        sampling: { mousemove: 50, scroll: 150 }
      };
      if (state.sdkConfig.mask_text_selectors) opts.maskTextSelector = state.sdkConfig.mask_text_selectors;
      if (state.sdkConfig.block_selectors) opts.blockSelector = state.sdkConfig.block_selectors;
      win.rrweb.record(opts);
      if (!state.replayTimer) {
        state.replayTimer = setInterval(function () { flushReplay(false); }, 5000);
      }
    }

    if (win.rrweb && typeof win.rrweb.record === "function") {
      beginRecord();
      return;
    }

    // Load self-hosted rrweb directly from Traction (zero external CDN dependency).
    var s = doc.createElement("script");
    s.src = state.host + endpointFor("rrweb");
    s.async = true;
    s.onload = beginRecord;
    (doc.head || doc.documentElement).appendChild(s);
  }

  // --- Multi-question Shadow-DOM In-App Surveys ---
  function loadSurveys() {
    fetch(state.host + endpointFor("surveys") + "?key=" + encodeURIComponent(state.apiKey), { credentials: "omit" })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (data) {
        if (!data || !data.surveys || !data.surveys.length) return;
        state.surveys = data.surveys;
        maybeShowSurvey("");
      })
      .catch(function () {});
  }

  function maybeShowSurvey(triggerEvent) {
    if (state.surveyShown || state.optedOut) return;
    for (var i = 0; i < state.surveys.length; i++) {
      var sv = state.surveys[i];
      if (shouldShowSurvey(sv, triggerEvent)) {
        state.surveyShown = true;
        renderSurveyWidget(sv);
        break;
      }
    }
  }

  function shouldShowSurvey(sv, triggerEvent) {
    try {
      if (win.localStorage.getItem("__traction_sv_" + sv.id)) return false;
    } catch (_) {}
    var t = sv.targeting || {};
    if (t.event_name) {
      if (!triggerEvent || triggerEvent !== t.event_name) return false;
    }
    if (t.url_contains && win.location.href.indexOf(t.url_contains) === -1) return false;
    if (t.flag_key) {
      var detail = state.flagDetails[t.flag_key];
      if (!detail) return false;
      if (t.flag_variant && String(detail.variant) !== String(t.flag_variant)) return false;
      if (!t.flag_variant && !detail.enabled) return false;
    }
    return sv.questions && sv.questions.length > 0;
  }

  function renderSurveyWidget(sv) {
    var host = doc.createElement("div");
    host.setAttribute("data-traction-ignore", "true");
    host.style.cssText = "position:fixed;right:20px;bottom:20px;z-index:2147483000;";
    var root = host.attachShadow ? host.attachShadow({ mode: "open" }) : host;
    var wrap = doc.createElement("div");
    wrap.style.cssText = "width:320px;background:#111318;color:#f3f4f6;border:1px solid #2a2f3a;border-radius:10px;padding:14px;font-family:system-ui,sans-serif;box-shadow:0 12px 32px rgba(0,0,0,.4);";
    root.appendChild(wrap);
    doc.body.appendChild(host);

    var step = 0;
    var answers = {};
    var close = function () {
      try { win.localStorage.setItem("__traction_sv_" + sv.id, "1"); } catch (_) {}
      if (host.parentNode) host.parentNode.removeChild(host);
    };
    var finish = function () {
      sendPayload(endpointFor("survey"), {
        api_key: state.apiKey, survey_id: sv.id, distinct_id: activeDistinctId(),
        session_id: getSessionId(), answers: answers, active_flags: activeFlagSnapshot(), url: win.location.href
      }, false);
      close();
    };
    var answerAndNext = function (q, val) {
      answers[q.id || ("q" + (step + 1))] = val;
      if (step + 1 < sv.questions.length) {
        step++;
        renderStep();
      } else {
        finish();
      }
    };

    function renderStep() {
      wrap.innerHTML = "";
      var q = sv.questions[step];
      if (sv.questions.length > 1) {
        var prog = doc.createElement("div");
        prog.textContent = (step + 1) + " / " + sv.questions.length;
        prog.style.cssText = "font-size:10px;color:#9ca3af;margin-bottom:4px;font-family:monospace;";
        wrap.appendChild(prog);
      }
      var title = doc.createElement("div");
      title.textContent = q.question || sv.name;
      title.style.cssText = "font-size:13px;font-weight:600;margin-bottom:10px;";
      wrap.appendChild(title);

      var btnStyle = "padding:6px 12px;background:#1b1f27;color:#f3f4f6;border:1px solid #2a2f3a;border-radius:6px;cursor:pointer;font-size:12px;";
      var primaryBtnStyle = "padding:6px 12px;background:#5e6ad2;color:#fff;border:none;border-radius:6px;cursor:pointer;font-size:12px;";

      if (q.type === "nps") {
        var row = doc.createElement("div");
        row.style.cssText = "display:flex;gap:3px;flex-wrap:wrap;margin-bottom:8px;";
        for (var n = 0; n <= 10; n++) {
          (function (score) {
            var b = doc.createElement("button");
            b.textContent = String(score);
            b.style.cssText = "flex:1;min-width:22px;padding:5px 0;background:#1b1f27;color:#f3f4f6;border:1px solid #2a2f3a;border-radius:4px;cursor:pointer;font-size:11px;";
            b.onclick = function () { answerAndNext(q, score); };
            row.appendChild(b);
          })(n);
        }
        wrap.appendChild(row);
      } else if (q.type === "rating") {
        var rrow = doc.createElement("div");
        rrow.style.cssText = "display:flex;gap:6px;margin-bottom:8px;";
        for (var s = 1; s <= 5; s++) {
          (function (score) {
            var b = doc.createElement("button");
            b.textContent = String(score);
            b.style.cssText = "flex:1;padding:7px 0;background:#1b1f27;color:#f3f4f6;border:1px solid #2a2f3a;border-radius:6px;cursor:pointer;font-size:12px;";
            b.onclick = function () { answerAndNext(q, score); };
            rrow.appendChild(b);
          })(s);
        }
        wrap.appendChild(rrow);
      } else if (q.type === "yes_no") {
        ["Yes", "No"].forEach(function (lbl) {
          var b = doc.createElement("button");
          b.textContent = lbl;
          b.style.cssText = "margin-right:6px;" + btnStyle;
          b.onclick = function () { answerAndNext(q, lbl); };
          wrap.appendChild(b);
        });
      } else if (q.type === "single_choice" && q.choices && q.choices.length) {
        q.choices.forEach(function (choice) {
          var b = doc.createElement("button");
          b.textContent = choice;
          b.style.cssText = "display:block;width:100%;text-align:left;margin-bottom:5px;" + btnStyle;
          b.onclick = function () { answerAndNext(q, choice); };
          wrap.appendChild(b);
        });
      } else if (q.type === "multi_choice" && q.choices && q.choices.length) {
        var selected = {};
        q.choices.forEach(function (choice) {
          var lbl = doc.createElement("label");
          lbl.style.cssText = "display:flex;align-items:center;gap:6px;font-size:12px;margin-bottom:5px;cursor:pointer;";
          var cb = doc.createElement("input");
          cb.type = "checkbox";
          cb.onchange = function () { selected[choice] = cb.checked; };
          lbl.appendChild(cb);
          lbl.appendChild(doc.createTextNode(choice));
          wrap.appendChild(lbl);
        });
        var nextBtn = doc.createElement("button");
        nextBtn.textContent = step + 1 < sv.questions.length ? "Next" : "Send";
        nextBtn.style.cssText = "margin-top:6px;" + primaryBtnStyle;
        nextBtn.onclick = function () {
          var picked = [];
          for (var k in selected) if (selected[k]) picked.push(k);
          answerAndNext(q, picked);
        };
        wrap.appendChild(nextBtn);
      } else {
        var inp = doc.createElement("textarea");
        inp.rows = 2;
        inp.placeholder = "Your feedback...";
        inp.style.cssText = "width:100%;box-sizing:border-box;background:#0a0b0e;color:#f3f4f6;border:1px solid #2a2f3a;border-radius:6px;padding:6px;font-size:12px;margin-bottom:8px;";
        var send = doc.createElement("button");
        send.textContent = step + 1 < sv.questions.length ? "Next" : "Send";
        send.style.cssText = primaryBtnStyle;
        send.onclick = function () { answerAndNext(q, inp.value); };
        wrap.appendChild(inp);
        wrap.appendChild(send);
      }

      var dismiss = doc.createElement("button");
      dismiss.textContent = "Dismiss";
      dismiss.style.cssText = "margin-left:8px;padding:6px 8px;background:transparent;color:#9ca3af;border:none;cursor:pointer;font-size:11px;";
      dismiss.onclick = close;
      wrap.appendChild(dismiss);
    }

    renderStep();
  }

  function hookHistory() {
    var origPush = win.history.pushState;
    var origReplace = win.history.replaceState;
    if (typeof origPush === "function") {
      win.history.pushState = function () {
        var res = origPush.apply(this, arguments);
        setTimeout(trackPageview, 0);
        return res;
      };
    }
    if (typeof origReplace === "function") {
      win.history.replaceState = function () {
        var res = origReplace.apply(this, arguments);
        setTimeout(trackPageview, 0);
        return res;
      };
    }
    win.addEventListener("popstate", trackPageview);
    win.addEventListener("pagehide", function () { flush(true); flushReplay(false); });
    doc.addEventListener("visibilitychange", function () {
      if (doc.visibilityState === "hidden") { flush(true); flushReplay(false); }
    });
  }

  function init(apiKey, opts) {
    if (!apiKey) return;
    state.apiKey = apiKey;
    opts = opts || {};
    var rawHost = opts.host ? opts.host : win.location.origin;
    var apiPath = opts.apiPath ? String(opts.apiPath).replace(/\/+$/, "") : "";
    if (apiPath && apiPath.indexOf("http") === 0) state.host = apiPath;
    else if (apiPath) state.host = rawHost.replace(/\/+$/, "") + (apiPath.charAt(0) === "/" ? apiPath : "/" + apiPath);
    else state.host = rawHost.replace(/\/+$/, "");
    state.useShortPaths = !!opts.shortPaths;
    state.streamFlags = !!opts.streamFlags;
    if (opts.persistence === "localStorage") state.persistence = "localStorage";
    if (opts.release) state.release = String(opts.release);
    if (opts.autocapture) { state.autocapture = true; hookAutocapture(); }
    loadOptOut();
    loadFlagsCache();
    // Support SSR bootstrap flags to eliminate UI flicker.
    if (opts.bootstrapFlags && typeof opts.bootstrapFlags === "object") {
      state.flags = opts.bootstrapFlags;
      state.flagsReady = true;
    }
    if (opts.bootstrapDetails && typeof opts.bootstrapDetails === "object") {
      state.flagDetails = opts.bootstrapDetails;
      state.flagsReady = true;
    }
    // Known from the start, so the first flags are already this person's.
    if (opts.groups && typeof opts.groups === "object") {
      for (var g in opts.groups) {
        if (opts.groups[g] && opts.groups[g].group_key) state.groups[g.toLowerCase()] = opts.groups[g];
      }
    }
    if (opts.distinctId) setIdentity(opts.distinctId, opts.userProps);
    // A second init, such as one from the React provider, only updates options.
    if (state.started) {
      reloadFlags();
      return;
    }
    state.started = true;
    getSessionId();
    hookHistory();
    hookErrors();
    trackPageview();
    reloadFlags();
    if (state.streamFlags) connectFlagStream();
  }

  win.traction = {
    __loaded: true,
    init: init,
    capture: capture,
    identify: identify,
    reset: reset,
    alias: alias,
    group: group,
    register: register,
    unregister: unregister,
    opt_out_capturing: optOutCapturing,
    opt_in_capturing: optInCapturing,
    has_opted_out_capturing: hasOptedOutCapturing,
    isFeatureEnabled: isFeatureEnabled,
    getFeatureFlag: getFeatureFlag,
    getFeatureFlagPayload: getFeatureFlagPayload,
    getFlags: getFlags,
    reloadFlags: reloadFlags,
    onFeatureFlags: onFeatureFlags,
    captureException: captureException,
    flush: function () { flush(false); }
  };

  var currentScript = doc.currentScript;
  if (!currentScript) {
    var scripts = doc.getElementsByTagName("script");
    for (var i = scripts.length - 1; i >= 0; i--) {
      if (scripts[i].getAttribute("data-key")) { currentScript = scripts[i]; break; }
    }
  }
  if (currentScript) {
    var key = currentScript.getAttribute("data-key");
    if (key) {
      var host = win.location.origin;
      var shortPaths = false;
      try {
        var parsedSrc = new URL(currentScript.src, win.location.href);
        host = parsedSrc.origin;
        shortPaths = /\/t\.js$/.test(parsedSrc.pathname);
      } catch (_) {}
      var dataApi = currentScript.getAttribute("data-api") || "";
      if (dataApi) shortPaths = true;
      init(key, {
        host: host,
        apiPath: dataApi,
        shortPaths: shortPaths,
        persistence: currentScript.getAttribute("data-persistence") || "cookieless",
        autocapture: currentScript.getAttribute("data-autocapture") === "true",
        streamFlags: currentScript.getAttribute("data-stream-flags") === "true",
        release: currentScript.getAttribute("data-release") || ""
      });
    }
  }
})(window, document);
