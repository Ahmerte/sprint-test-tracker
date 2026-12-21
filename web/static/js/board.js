// Sprint board refresh (FR-22, FR-23). Owner: Murat.
// Every 5 seconds it reads GET /api/sprints/{id}/board and redraws the numbers,
// the cards and the recent runs. The server calculates every status; this file
// only shows them. Texts go in with textContent, never as HTML, so a title
// like "<script>" stays plain text.
(function () {
  "use strict";
  var root = document.getElementById("board");
  if (!root) return;
  var url = "/api/sprints/" + root.dataset.sprintId + "/board";
  // Same labels and classes as statusPill in status.go.
  var testPills = { passed: ["Passed", "pill-pass"], failed: ["Failed", "pill-fail"], not_run: ["Not run", "pill-off"] };

  // el makes an element with a class and a text.
  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function link(href, text) {
    var a = el("a", "", text);
    a.href = href;
    return a;
  }

  function card(c) {
    var li = el("li", "board-card");
    var info = el("span");
    var tests = c.total_tests ? c.passed_tests + "/" + c.total_tests + " tests passed" : "No test cases";
    info.append(el("span", "pill priority-" + c.priority, c.priority), " · " + tests);
    li.append(link("/requirements/" + c.requirement_id, c.title), el("span", "muted", c.epic_title), info);
    return li;
  }

  function runRow(run) {
    var tr = el("tr"), first = el("td"), result = el("td"), pill = testPills[run.status];
    first.append(link("/runs/" + run.id, "Run #" + run.id));
    result.append(el("span", "pill " + pill[1], pill[0]));
    // toISOString is always UTC: "2026-12-22T10:30:00.000Z" -> "2026-12-22 10:30".
    var started = new Date(run.started_at).toISOString().slice(0, 16).replace("T", " ");
    tr.append(first, el("td", "", run.test_case_title), el("td", "", started), result,
      el("td", "", run.passed_steps + "/" + run.total_steps));
    return tr;
  }

  function show(board) {
    root.querySelectorAll("[data-count]").forEach(function (node) {
      node.textContent = board.summary[node.dataset.count];
    });
    document.getElementById("board-progress").value = board.summary.verified_percent;
    root.querySelectorAll("[data-column]").forEach(function (list) {
      var cards = board.columns[list.dataset.column].map(card);
      list.replaceChildren.apply(list, cards.length ? cards : [el("li", "muted", "No requirements")]);
    });
    var runs = document.getElementById("board-runs"), body = runs.querySelector("tbody");
    body.replaceChildren.apply(body, board.recent_runs.map(runRow));
    runs.hidden = board.recent_runs.length === 0;
    document.getElementById("board-no-runs").hidden = !runs.hidden;
  }

  var lastText = "";
  function refresh() {
    if (document.hidden) return; // nobody is looking at this tab
    fetch(url).then(function (r) {
      if (!r.ok) throw new Error("status " + r.status);
      return r.text();
    }).then(function (text) {
      document.getElementById("board-error").hidden = true;
      if (text === lastText) return; // no change: keep the page (and keyboard focus) as it is
      show(JSON.parse(text));
      lastText = text;
    }).catch(function () {
      document.getElementById("board-error").hidden = false;
    });
  }

  setInterval(refresh, 5000);
  // Coming back to the tab refreshes at once instead of after up to 5 seconds.
  document.addEventListener("visibilitychange", refresh);
})();
