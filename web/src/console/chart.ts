import type { ConsoleCount } from "../sdk";
import { h, num, t, table, tCount } from "./ui";

const SVG = "http://www.w3.org/2000/svg";
const width = 600;
const height = 150;

function svg<K extends keyof SVGElementTagNameMap>(tag: K, attrs: Record<string, string | number>) {
  const element = document.createElementNS(SVG, tag);
  for (const [name, value] of Object.entries(attrs)) element.setAttribute(name, String(value));
  return element;
}

/**
 * A single-series bar chart of message counts, oldest first. The SVG scales
 * uniformly with its container; each column has a full-height hit area with a
 * native tooltip, and the same figures are available as a text summary and an
 * expandable data table.
 */
export function barChart(title: string, series: ConsoleCount[], label: (at: string) => string) {
  const total = series.reduce((sum, point) => sum + point.count, 0);
  const peak = series.reduce<ConsoleCount | undefined>((best, point) => !best || point.count > best.count ? point : best, undefined);
  const max = Math.max(1, peak?.count ?? 0);
  const summary = total && peak ? tCount("chartSummary", total, { total: num(total), peak: num(peak.count), time: label(peak.at) }) : t("chartEmpty");
  if (!series.length) return h("figure", { class: "chart is-empty" }, h("figcaption", {}, h("strong", {}, title), h("span", {}, summary)));
  const chart = svg("svg", { viewBox: `0 0 ${width} ${height}`, role: "img", "aria-label": title + ". " + summary, class: "bars" });
  chart.append(svg("line", { x1: 0, x2: width, y1: height - 0.5, y2: height - 0.5, class: "baseline" }));
  for (const ratio of [0.5, 1]) {
    const at = (height - ratio * (height - 6)).toFixed(1);
    chart.append(svg("line", { x1: 0, x2: width, y1: at, y2: at, class: "grid" }));
  }
  // A quiet period still shows its axis, with the series resting on zero.
  if (!total) chart.append(svg("line", { x1: 0, x2: width, y1: height - 1, y2: height - 1, class: "zero" }));
  const step = width / Math.max(1, series.length);
  const bar = Math.max(1, step - 2);
  series.forEach((point, index) => {
    const x = index * step + 1;
    const column = svg("g", { class: "column" });
    const tip = svg("title", {});
    tip.textContent = label(point.at) + ": " + num(point.count);
    column.append(tip, svg("rect", { x: index * step, y: 0, width: step, height, class: "hit" }));
    if (point.count > 0) {
      const barHeight = Math.max(2, (point.count / max) * (height - 6));
      const top = height - barHeight;
      const radius = Math.min(3, bar / 2, barHeight);
      column.append(svg("path", {
        class: "bar",
        d: `M${x},${height} V${top + radius} Q${x},${top} ${x + radius},${top} H${x + bar - radius} Q${x + bar},${top} ${x + bar},${top + radius} V${height} Z`,
      }));
    }
    chart.append(column);
  });
  const first = series[0];
  const last = series.at(-1);
  return h("figure", { class: "chart" },
    h("figcaption", {}, h("strong", {}, title), h("span", {}, summary)),
    h("div", { class: "chart-plot" }, h("span", { class: "chart-max" }, num(max)), chart),
    first && last ? h("div", { class: "chart-axis", "aria-hidden": "true" }, h("span", {}, label(first.at)), h("span", {}, label(last.at))) : null,
    h("details", { class: "chart-data" }, h("summary", {}, t("showData")),
      table(title, [
        { label: t("time"), value: (point: ConsoleCount) => label(point.at), primary: true },
        { label: t("count"), value: (point: ConsoleCount) => num(point.count), numeric: true },
      ], [...series].reverse())));
}

/** A decorative area sparkline of the same counts; the numbers are shown elsewhere on the page. */
export function sparkline(series: ConsoleCount[]) {
  const w = 240, ht = 48;
  const max = Math.max(1, ...series.map(point => point.count));
  const step = w / Math.max(1, series.length - 1);
  const points = series.map((point, index) => [index * step, ht - 2 - (point.count / max) * (ht - 6)]);
  const line = points.map(([x, y], index) => (index ? "L" : "M") + x.toFixed(1) + "," + y.toFixed(1)).join(" ");
  const chart = svg("svg", { viewBox: `0 0 ${w} ${ht}`, preserveAspectRatio: "none", class: "spark", "aria-hidden": "true", focusable: "false" });
  if (points.length > 1) chart.append(svg("path", { d: line + ` L${w},${ht} L0,${ht} Z`, class: "spark-area" }), svg("path", { d: line, class: "spark-line" }));
  return chart;
}

export interface Series { label: string; tone: "a" | "b"; values: (number | null)[] }

/** Rounds a chart ceiling up to 1, 2 or 5 times a power of ten. */
function ceiling(value: number) {
  if (value <= 1) return 1;
  const power = 10 ** Math.floor(Math.log10(value));
  return [1, 2, 5, 10].map(step => step * power).find(step => step >= value)!;
}

/**
 * A time-series line chart, oldest first. Null values are gaps (minutes no
 * replica sampled). Every column has a hover target with a native tooltip, the
 * newest point of each line is marked, and the figures are also available as
 * an expandable data table.
 */
export function lineChart(title: string, current: string, series: Series[], times: string[], label: (at: string) => string) {
  const w = 600, ht = 160;
  const values = series.flatMap(line => line.values.filter((value): value is number => value !== null));
  const top = ceiling(Math.max(0, ...values));
  const peak = Math.max(0, ...values);
  const step = w / Math.max(1, times.length - 1);
  const y = (value: number) => ht - 4 - (value / top) * (ht - 12);
  const chart = svg("svg", { viewBox: `0 0 ${w} ${ht}`, preserveAspectRatio: "none", role: "img", class: "lines",
    "aria-label": title + ". " + t("lineSummary", { current, peak: num(peak, 1) }) });
  for (const ratio of [0, 0.5, 1]) {
    const at = (y(top * ratio)).toFixed(1);
    chart.append(svg("line", { x1: 0, x2: w, y1: at, y2: at, class: ratio ? "grid" : "baseline" }));
  }
  for (const line of series) {
    let path = "";
    let open = false;
    let start = 0;
    const areas: string[] = [];
    line.values.forEach((value, index) => {
      if (value === null) {
        if (open) areas.push(path.slice(path.lastIndexOf("M")) + ` L${(index - 1) * step},${ht} L${start * step},${ht} Z`);
        open = false;
        return;
      }
      path += (open ? " L" : " M") + (index * step).toFixed(1) + "," + y(value).toFixed(1);
      if (!open) start = index;
      open = true;
    });
    if (open) areas.push(path.slice(path.lastIndexOf("M")) + ` L${(line.values.length - 1) * step},${ht} L${start * step},${ht} Z`);
    if (line.tone === "a") for (const area of areas) chart.append(svg("path", { d: area, class: "area tone-a" }));
    if (path) chart.append(svg("path", { d: path.trim(), class: "line tone-" + line.tone, "vector-effect": "non-scaling-stroke" }));
  }
  times.forEach((at, index) => {
    const column = svg("g", { class: "column" });
    const tip = svg("title", {});
    tip.textContent = label(at) + "\n" + series.map(line => line.label + ": " + (line.values[index] === null ? t("notSampled") : num(line.values[index]!, 1))).join("\n");
    const x = index * step;
    column.append(tip,
      svg("line", { x1: x, x2: x, y1: 0, y2: ht, class: "cursor", "vector-effect": "non-scaling-stroke" }),
      svg("rect", { x: x - step / 2, y: 0, width: step, height: ht, class: "hit" }));
    chart.append(column);
  });
  const box = h("div", { class: "line-box" }, chart);
  for (const line of series) {
    const last = line.values.at(-1);
    if (last === null || last === undefined) continue;
    box.append(h("span", { class: "now-dot tone-" + line.tone, style: `top:${(y(last) / ht * 100).toFixed(2)}%`, "aria-hidden": "true" }));
  }
  const plot = h("div", { class: "chart-plot" }, h("span", { class: "chart-max" }, num(top)), box);
  const first = times[0];
  const end = times.at(-1);
  return h("figure", { class: "chart trend" },
    h("figcaption", {}, h("strong", {}, title), h("span", { class: "now" }, current)),
    series.length > 1 ? h("ul", { class: "legend" }, ...series.map(line => h("li", { class: "tone-" + line.tone }, line.label))) : null,
    plot,
    first && end ? h("div", { class: "chart-axis", "aria-hidden": "true" }, h("span", {}, label(first)), h("span", {}, label(end))) : null,
    h("details", { class: "chart-data" }, h("summary", {}, t("showData")),
      table(title, [
        { label: t("time"), value: (index: number) => label(times[index]), primary: true },
        ...series.map(line => ({ label: line.label, value: (index: number) => line.values[index] === null ? "—" : num(line.values[index]!, 1), numeric: true })),
      ], times.map((_, index) => index).reverse())));
}
