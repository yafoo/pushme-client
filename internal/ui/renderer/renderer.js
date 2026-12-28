(() => {
  "use strict";
  const params = new URLSearchParams(location.search);
  const id = Number(params.get("id") || 0);
  const status = document.getElementById("status");
  const chartEl = document.getElementById("chart");
  const frame = document.getElementById("frame");
  const colorScheme = window.matchMedia ? window.matchMedia("(prefers-color-scheme: dark)") : null;
  const transparentSurface = params.get("surface") === "transparent";
  if (transparentSurface) document.documentElement.dataset.surface = "transparent";
  const chartBackground = transparentSurface ? { light: "transparent", dark: "transparent" } : { light: "#ffffff", dark: "#24272d" };
  let chart = null;
  let current = null;
  let themeMode = normalizeTheme(params.get("theme"));

  function normalizeTheme(mode) {
    mode = String(mode || "").trim().toLowerCase();
    return mode === "light" || mode === "dark" ? mode : "system";
  }

  function resolvedTheme() {
    if (themeMode === "light" || themeMode === "dark") return themeMode;
    return colorScheme && colorScheme.matches ? "dark" : "light";
  }

  function disposeChart() {
    if (chart) chart.dispose();
    chart = null;
  }

  function drawChart(option, theme) {
    disposeChart();
    // Recreate with ECharts' own dark palette; unspecified axes, legends,
    // tooltips and split lines then follow dark mode without mutating the
    // sender's option. Only the page canvas color is matched to the app.
    chart = echarts.init(chartEl, theme === "dark" ? "dark" : null);
    const rendered = Object.assign({}, option);
    if (transparentSurface) rendered.backgroundColor = "transparent";
    else if (!rendered.backgroundColor) rendered.backgroundColor = chartBackground[theme];
    chart.setOption(rendered, true);
    chart.resize();
  }

  function refreshTheme() {
    const theme = resolvedTheme();
    document.documentElement.dataset.theme = theme;
    if (current && current.type === "echarts") {
      drawChart(current.option, theme);
    }
  }

  // The host calls this for every open chart/dashboard when the saved theme
  // changes. The startup query parameter covers windows opened later.
  window.setPushMeTheme = function(mode) {
    themeMode = normalizeTheme(mode);
    refreshTheme();
  };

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
      current = { type: "echarts", option };
      drawChart(option, resolvedTheme());
      return;
    }
    if (data.type === "svg") {
      current = { type: "svg" };
      const canvas = transparentSurface ? "transparent" : "#fff";
      const markup = '<!doctype html><meta charset="utf-8"><style>html,body{margin:0;background:' + canvas + '}svg{display:block;width:100%;height:auto}</style>' + data.content;
      showFrame(markup, false);
      return;
    }
    if (data.type === "html") {
      current = { type: "html" };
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
  if (colorScheme) {
    const onSchemeChange = () => { if (themeMode === "system") refreshTheme(); };
    if (colorScheme.addEventListener) colorScheme.addEventListener("change", onSchemeChange);
    else if (colorScheme.addListener) colorScheme.addListener(onSchemeChange);
  }
  refreshTheme();
  if (window.mygo && window.mygo.on) {
    window.mygo.on("rich:updated", (payload) => {
      if (payload && Number(payload.id) === id) load().catch(fail);
    });
  }
  load().catch(fail);
})();
