(() => {
  "use strict";
  const id = Number(new URLSearchParams(location.search).get("id") || 0);
  const status = document.getElementById("status");
  const chartEl = document.getElementById("chart");
  const frame = document.getElementById("frame");
  let chart = null;

  function fail(err) {
    status.style.display = "block";
    chartEl.style.display = "none";
    frame.style.display = "none";
    status.textContent = "无法显示此内容：" + (err && err.message ? err.message : String(err));
  }

  function showFrame(markup, allowScripts) {
    chartEl.style.display = "none";
    status.style.display = "none";
    frame.style.display = "block";
    frame.setAttribute("sandbox", allowScripts ? "allow-scripts" : "");
    frame.srcdoc = markup;
  }

  function render(data) {
    if (!data || !data.type) throw new Error("内容不存在");
    if (data.type === "echarts") {
      frame.style.display = "none";
      status.style.display = "none";
      chartEl.style.display = "block";
      let option;
      try { option = JSON.parse(data.content || "{}"); } catch (e) { throw new Error("ECharts 配置不是有效 JSON"); }
      if (!chart) chart = echarts.init(chartEl);
      chart.setOption(option, true);
      chart.resize();
      return;
    }
    if (data.type === "svg") {
      const markup = '<!doctype html><meta charset="utf-8"><style>html,body{margin:0;background:#fff}svg{display:block;width:100%;height:auto}</style>' + data.content;
      showFrame(markup, false);
      return;
    }
    if (data.type === "html") {
      showFrame(data.content || "", Boolean(data.allowJS));
      return;
    }
    throw new Error("不支持的富内容类型: " + data.type);
  }

  async function load() {
    if (!window.mygo || !window.mygo.call) throw new Error("MyGo 运行时不可用");
    const data = await window.mygo.call("Rich.GetContent", id);
    render(data);
  }

  window.addEventListener("resize", () => { if (chart) chart.resize(); });
  if (window.mygo && window.mygo.on) {
    window.mygo.on("rich:updated", (payload) => {
      if (payload && Number(payload.id) === id) load().catch(fail);
    });
  }
  load().catch(fail);
})();
