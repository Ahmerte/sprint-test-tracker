(function () {
  "use strict";
  var root = document.getElementById("chat");
  if (!root) return;
  var log = document.getElementById("chat-log"), form = document.getElementById("chat-form"), input = document.getElementById("chat-input");
  var history = [];
  function add(role, text) {
    var li = document.createElement("li"); li.className = role; li.textContent = text;
    log.appendChild(li); log.scrollTop = log.scrollHeight;
  }
  input.addEventListener("keydown", function (e) {
    if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); form.requestSubmit(); }
  });
  form.addEventListener("submit", function (e) {
    e.preventDefault();
    var msg = input.value.trim();
    if (!msg) return;
    add("user", msg); input.value = "";
    var btn = form.querySelector("button"); btn.disabled = true;
    fetch("/api/chat", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ message: msg, history: history, lang: root.dataset.lang })
    }).then(function (r) { return r.json().then(function (j) { return { ok: r.ok, j: j }; }); })
      .then(function (res) {
        if (!res.ok || !res.j.reply) throw new Error("bad");
        add("assistant", res.j.reply);
        history.push({ role: "user", content: msg }, { role: "assistant", content: res.j.reply });
        history = history.slice(-10);
      })
      .catch(function () { add("error", root.dataset.error); })
      .finally(function () { btn.disabled = false; input.focus(); });
  });
})();
