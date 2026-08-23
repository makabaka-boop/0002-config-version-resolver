(function () {
  "use strict";

  const API = "/api/v1/parses";

  function show(page) {
    document.querySelectorAll(".page").forEach(function (p) {
      p.classList.toggle("active", p.id === "page-" + page);
    });
  }
  document.querySelectorAll("nav a").forEach(function (a) {
    a.addEventListener("click", function (e) {
      e.preventDefault();
      show(this.getAttribute("data-page"));
    });
  });

  // ---- Submit ----
  var submitBtn = document.getElementById("submit-btn");
  var submitResult = document.getElementById("submit-result");
  var validationMsg = document.getElementById("validation-msg");
  var input = document.getElementById("manifest-input");

  submitBtn.addEventListener("click", function () {
    validationMsg.textContent = "";
    submitResult.textContent = "";
    var payload;
    try {
      payload = JSON.parse(input.value);
    } catch (e) {
      validationMsg.textContent = "Invalid JSON: " + e.message;
      validationMsg.className = "hint err";
      return;
    }
    if (!payload.packages || !Array.isArray(payload.packages)) {
      validationMsg.textContent = "Missing 'packages' array";
      validationMsg.className = "hint err";
      return;
    }
    fetch(API, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    })
      .then(function (r) { return r.json().then(function (b) { return { status: r.status, body: b }; }); })
      .then(function (res) {
        var s = res.status === 201 ? "ok" : "err";
        submitResult.className = s;
        submitResult.textContent = "HTTP " + res.status + " — id=" + res.body.id + " status=" + res.body.status;
      })
      .catch(function (e) { submitResult.className = "err"; submitResult.textContent = String(e); });
  });

  // ---- History ----
  var page = 1;
  var statusFilter = document.getElementById("status-filter");
  var historyTbody = document.querySelector("#history-table tbody");
  var historyPage = document.getElementById("history-page");

  function loadHistory() {
    var q = API + "?page=" + page + "&size=20";
    if (statusFilter.value) q += "&status=" + encodeURIComponent(statusFilter.value);
    fetch(q)
      .then(function (r) { return r.json(); })
      .then(function (data) {
        historyTbody.innerHTML = "";
        historyPage.textContent = data.page + " / " + Math.ceil(data.total / data.size || 1);
        (data.items || []).forEach(function (it) {
          var tr = document.createElement("tr");
          tr.innerHTML = "<td>" + it.id + "</td><td>" + it.status + "</td><td></td>";
          tr.addEventListener("click", function () {
            loadDetail(it.id);
          });
          historyTbody.appendChild(tr);
        });
      });
  }
  document.getElementById("history-refresh").addEventListener("click", loadHistory);
  document.getElementById("history-prev").addEventListener("click", function () { if (page > 1) { page--; loadHistory(); } });
  document.getElementById("history-next").addEventListener("click", function () { page++; loadHistory(); });
  statusFilter.addEventListener("change", function () { page = 1; loadHistory(); });

  // ---- Detail ----
  var detailStatus = document.getElementById("detail-status");
  var detailResults = document.getElementById("detail-results");
  var detailConflicts = document.getElementById("detail-conflicts");

  function loadDetail(id) {
    show("detail");
    detailStatus.textContent = "";
    detailResults.textContent = "";
    detailConflicts.textContent = "";
    Promise.all([
      fetch(API + "/" + id).then(function (r) { return r.status === 404 ? null : r.json(); }),
      fetch(API + "/" + id + "/result").then(function (r) { return r.status === 200 ? r.json() : null; }),
      fetch(API + "/" + id + "/conflicts").then(function (r) { return r.status === 200 ? r.json() : null; })
    ]).then(function (parts) {
      var meta = parts[0];
      var results = parts[1];
      var conflicts = parts[2];
      if (!meta) { detailStatus.textContent = "Not found"; return; }
      detailStatus.innerHTML = "<strong>Status:</strong> " + meta.status +
        (meta.error_code ? " <span class='err'>" + meta.error_code + "</span>" : "") +
        (meta.error_message ? " — " + meta.error_message : "");
      if (results) {
        var html = "<h3>Locked Results</h3><table><thead><tr><th>Package</th><th>Version</th></tr></thead><tbody>";
        results.forEach(function (r) { html += "<tr><td>" + r.package_name + "</td><td>" + r.locked_version + "</td></tr>"; });
        html += "</tbody></table>";
        detailResults.innerHTML = html;
        loadGraph(id);
      }
      if (conflicts) {
        var ch = "<h3>Conflicts</h3><table><thead><tr><th>Target</th><th>Subject</th><th>A</th><th>B</th></tr></thead><tbody>";
        conflicts.forEach(function (c) { ch += "<tr><td>" + c.target_package + "</td><td>" + c.subject_package + "</td><td>" + c.constraint_a + "</td><td>" + c.constraint_b + "</td></tr>"; });
        ch += "</tbody></table>";
        detailConflicts.innerHTML = ch;
      }
    });
  }
  document.getElementById("detail-load").addEventListener("click", function () {
    loadDetail(document.getElementById("detail-id").value.trim());
  });

  function loadGraph(id) {
    fetch(API + "/" + id + "/graph")
      .then(function (r) { return r.status === 200 ? r.json() : null; })
      .then(function (g) { if (g) { drawGraph(g); } });
  }

  function drawGraph(g) {
    var canvas = document.getElementById("dep-graph");
    var ctx = canvas.getContext("2d");
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    var nodes = g.nodes || [];
    if (nodes.length === 0) return;
    var pos = {};
    var n = nodes.length;
    var cx = canvas.width / 2;
    var cy = canvas.height / 2;
    var radius = Math.min(cx, cy) - 60;
    nodes.forEach(function (nd, i) {
      var a = (2 * Math.PI * i) / n;
      pos[nd.name] = { x: cx + radius * Math.cos(a), y: cy + radius * Math.sin(a) };
    });
    ctx.strokeStyle = "#94a3b8";
    (g.edges || []).forEach(function (e) {
      var f = pos[e.from], t = pos[e.to];
      if (!f || !t) return;
      ctx.beginPath();
      ctx.moveTo(f.x, f.y);
      ctx.lineTo(t.x, t.y);
      ctx.stroke();
    });
    nodes.forEach(function (nd) {
      var p = pos[nd.name];
      ctx.beginPath();
      ctx.arc(p.x, p.y, 24, 0, 2 * Math.PI);
      ctx.fillStyle = "#2563eb";
      ctx.fill();
      ctx.fillStyle = "#fff";
      ctx.font = "11px sans-serif";
      ctx.textAlign = "center";
      ctx.fillText(nd.name, p.x, p.y + 3);
    });
  }

  // ---- Health ----
  function pollHealth() {
    fetch("/healthz")
      .then(function (r) { return r.json().then(function (b) { return { s: r.status, b: b }; }); })
      .then(function (res) {
        document.getElementById("health-status").textContent =
          "HTTP " + res.s + " — status=" + res.b.status;
      })
      .catch(function (e) { document.getElementById("health-status").textContent = String(e); });
  }
  setInterval(pollHealth, 3000);
  pollHealth();

  loadHistory();
})();
