// Fake live console: scrolls made-up status lines. Purely decorative.
(function () {
  "use strict";
  var list = document.getElementById("console-lines");
  if (!list) return;
  var tr = list.dataset.lang !== "en";
  var lines = tr ? [
    ["ok", "lab-01 · mantık analizörü bağlandı"],
    ["info", "build #{n} · go test ./... geçti"],
    ["ok", "pcb-v3 · DRC kontrolü temiz"],
    ["info", "ml-cluster · eğitim adımı {n}/500"],
    ["warn", "sensor-node-7 · sıcaklık 41°C"],
    ["ok", "deploy · showcase sürümü yayında"],
    ["info", "router-lab · paket kaybı %0.{d}"],
    ["ok", "capstone · {n} commit birleştirildi"],
    ["info", "fpga-dev · sentez tamamlandı"],
    ["ok", "healthz · 200 OK"]
  ] : [
    ["ok", "lab-01 · logic analyzer attached"],
    ["info", "build #{n} · go test ./... passed"],
    ["ok", "pcb-v3 · DRC check clean"],
    ["info", "ml-cluster · training step {n}/500"],
    ["warn", "sensor-node-7 · temperature 41°C"],
    ["ok", "deploy · showcase release is live"],
    ["info", "router-lab · packet loss 0.{d}%"],
    ["ok", "capstone · {n} commits merged"],
    ["info", "fpga-dev · synthesis complete"],
    ["ok", "healthz · 200 OK"]
  ];
  var tags = { ok: "[ OK ]", info: "[INFO]", warn: "[WARN]" };
  var max = 8, i = 0;
  function pad(x) { return x < 10 ? "0" + x : "" + x; }
  function add() {
    var item = lines[i++ % lines.length];
    var text = item[1].replace("{n}", String(100 + Math.floor(Math.random() * 400))).replace("{d}", String(Math.floor(Math.random() * 9)));
    var d = new Date();
    var li = document.createElement("li");
    var t = document.createElement("span"); t.className = "t"; t.textContent = pad(d.getHours()) + ":" + pad(d.getMinutes()) + ":" + pad(d.getSeconds()) + " ";
    var s = document.createElement("span"); s.className = item[0]; s.textContent = tags[item[0]] + " ";
    li.appendChild(t); li.appendChild(s); li.appendChild(document.createTextNode(text));
    list.appendChild(li);
    while (list.children.length > max) list.removeChild(list.firstChild);
  }
  for (var k = 0; k < 5; k++) add();
  var reduce = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  setInterval(add, reduce ? 4000 : 1400);
})();
