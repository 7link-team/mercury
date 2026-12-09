import type { ConsoleCount } from "../sdk";
import { h, num, t, table } from "./ui";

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
  const summary = total && peak ? t("chartSummary", { total: num(total), peak: num(peak.count), time: label(peak.at) }) : t("chartEmpty");
  const chart = svg("svg", { viewBox: `0 0 ${width} ${height}`, role: "img", "aria-label": title + ". " + summary, class: "bars" });
  chart.append(svg("line", { x1: 0, x2: width, y1: height - 0.5, y2: height - 0.5, class: "baseline" }));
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
    h("div", { class: "chart-plot" }, h("span", { class: "chart-max" }, num(peak?.count ?? 0)), chart),
    first && last ? h("div", { class: "chart-axis", "aria-hidden": "true" }, h("span", {}, label(first.at)), h("span", {}, label(last.at))) : null,
    h("details", { class: "chart-data" }, h("summary", {}, t("showData")),
      table(title, [
        { label: t("time"), value: (point: ConsoleCount) => label(point.at), primary: true },
        { label: t("count"), value: (point: ConsoleCount) => num(point.count), numeric: true },
      ], [...series].reverse())));
}
