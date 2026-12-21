/*! Traction Analytics SDK v1.0.0 — Cookieless Web & Product Analytics, Feature Flags & Session Replay */
(function (win, doc) {
  "use strict";
  if (win.traction && win.traction.__loaded) return;

  var state = {
    apiKey: "",
    host: "",
    useShortPaths: false,
    distinctId: "",
    userProps: {},
    sessionId: "",
    flags: {},
    replayEnabled: false,
    replayStarted: false,
    replayBuffer: [],
    replayHasErrors: false,
    queue: [],
    flushTimer: null,
    lastUrl: ""
  };

  function endpointFor(kind) {
    if (state.useShortPaths) {
      if (kind === "batch") return "/e";
      if (kind === "flags") return "/f";
      if (kind === "replay") return "/r";
    }
    if (kind === "batch") return "/ingest/batch";
    if (kind === "flags") return "/ingest/flags";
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

  // Cookieless ephemeral session ID (sessionStorage only, zero cookies)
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
    if (!state.apiKey || !state.host) return;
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
    if (state.queue.length === 0) return;
    var events = state.queue.splice(0, state.queue.length);
    sendPayload(
      endpointFor("batch"),
      {
        api_key: state.apiKey,
        events: events
      },
      !!useBeacon
    );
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

  function capture(eventName, properties) {
    if (!eventName || !state.apiKey) return;
    var href = win.location.href;
    var utms = parseUtms(href);
    state.queue.push({
      event: String(eventName),
      distinct_id: state.distinctId || "",
      session_id: getSessionId(),
      url: href,
      pathname: win.location.pathname || "/",
      referrer: doc.referrer || "",
      utm_source: utms.utm_source,
      utm_medium: utms.utm_medium,
      utm_campaign: utms.utm_campaign,
      properties: properties && typeof properties === "object" ? properties : {},
      timestamp: new Date().toISOString()
    });
    scheduleFlush();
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
        distinct_id: state.distinctId || "",
        properties: state.userProps
      }),
      credentials: "omit"
    })
      .then(function (res) {
        return res.ok ? res.json() : null;
      })
      .then(function (data) {
        if (!data) return state.flags;
        state.flags = data.flags || {};
        if (data.replay_enabled && !state.replayStarted) {
          state.replayEnabled = true;
          startReplay();
        }
        return state.flags;
      })
      .catch(function () {
        return state.flags;
      });
  }

  function identify(distinctId, props) {
    if (!distinctId) return;
    state.distinctId = String(distinctId);
    if (props && typeof props === "object") {
      for (var k in props) {
        if (Object.prototype.hasOwnProperty.call(props, k)) {
          state.userProps[k] = props[k];
        }
      }
    }
    capture("$identify", state.userProps);
    reloadFlags();
  }

  function isFeatureEnabled(flagKey) {
    return !!state.flags[flagKey];
  }

  function getFlags() {
    var out = {};
    for (var k in state.flags) {
      if (Object.prototype.hasOwnProperty.call(state.flags, k)) out[k] = state.flags[k];
    }
    return out;
  }

  // --- On-Demand Session Replay (rrweb + gzip compression) ---
  function flushReplay() {
    if (state.replayBuffer.length === 0 || !state.apiKey) return;
    var chunk = state.replayBuffer.splice(0, state.replayBuffer.length);
    var payload = JSON.stringify({
      api_key: state.apiKey,
      session_id: getSessionId(),
      distinct_id: state.distinctId || "",
      has_errors: state.replayHasErrors,
      events: chunk
    });
    state.replayHasErrors = false;
    var url = state.host + endpointFor("replay") + "?key=" + encodeURIComponent(state.apiKey);

    if (typeof CompressionStream === "function") {
      try {
        var stream = new Blob([payload]).stream().pipeThrough(new CompressionStream("gzip"));
        new Response(stream)
          .blob()
          .then(function (gzBlob) {
            return fetch(url, {
              method: "POST",
              headers: {
                "Content-Type": "application/json",
                "Content-Encoding": "gzip",
                "X-Traction-Key": state.apiKey
              },
              body: gzBlob,
              keepalive: true,
              credentials: "omit"
            });
          })
          .catch(function () {});
        return;
      } catch (_) {}
    }

    fetch(url, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Traction-Key": state.apiKey
      },
      body: payload,
      keepalive: true,
      credentials: "omit"
    }).catch(function () {});
  }

  function startReplay() {
    if (state.replayStarted) return;
    state.replayStarted = true;

    win.addEventListener("error", function () {
      state.replayHasErrors = true;
    });
    win.addEventListener("unhandledrejection", function () {
      state.replayHasErrors = true;
    });

    function beginRecord() {
      if (!win.rrweb || typeof win.rrweb.record !== "function") return;
      win.rrweb.record({
        emit: function (event) {
          state.replayBuffer.push(event);
          if (state.replayBuffer.length >= 60) {
            flushReplay();
          }
        },
        maskAllInputs: true,
        sampling: {
          mousemove: 50,
          scroll: 150
        }
      });
      setInterval(flushReplay, 5000);
    }

    if (win.rrweb && typeof win.rrweb.record === "function") {
      beginRecord();
      return;
    }

    var s = doc.createElement("script");
    s.src = "https://cdn.jsdelivr.net/npm/rrweb@2.0.0-alpha.4/dist/rrweb.min.js";
    s.async = true;
    s.onload = beginRecord;
    (doc.head || doc.documentElement).appendChild(s);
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
    win.addEventListener("pagehide", function () {
      flush(true);
      flushReplay();
    });
    doc.addEventListener("visibilitychange", function () {
      if (doc.visibilityState === "hidden") {
        flush(true);
        flushReplay();
      }
    });
  }

  function init(apiKey, opts) {
    if (!apiKey) return;
    state.apiKey = apiKey;
    var rawHost = opts && opts.host ? opts.host : win.location.origin;
    var apiPath = opts && opts.apiPath ? String(opts.apiPath).replace(/\/+$/, "") : "";
    if (apiPath && apiPath.indexOf("http") === 0) {
      state.host = apiPath;
    } else if (apiPath) {
      state.host = rawHost.replace(/\/+$/, "") + (apiPath.charAt(0) === "/" ? apiPath : "/" + apiPath);
    } else {
      state.host = rawHost.replace(/\/+$/, "");
    }
    state.useShortPaths = !!(opts && opts.shortPaths);
    getSessionId();
    hookHistory();
    trackPageview();
    reloadFlags();
  }

  win.traction = {
    __loaded: true,
    init: init,
    capture: capture,
    identify: identify,
    isFeatureEnabled: isFeatureEnabled,
    getFlags: getFlags,
    reloadFlags: reloadFlags,
    flush: function () {
      flush(false);
    }
  };

  // Auto-init from <script defer src="https://.../sdk.js" data-key="pk_..." data-api="/_t"></script>
  var currentScript = doc.currentScript;
  if (!currentScript) {
    var scripts = doc.getElementsByTagName("script");
    for (var i = scripts.length - 1; i >= 0; i--) {
      if (scripts[i].getAttribute("data-key")) {
        currentScript = scripts[i];
        break;
      }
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
      init(key, { host: host, apiPath: dataApi, shortPaths: shortPaths });
    }
  }
})(window, document);
