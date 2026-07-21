import { useEffect, useRef } from "react";
import uPlot from "uplot";
import "uplot/dist/uPlot.min.css";
import type { Point } from "../lib/metrics";

// A single-series time chart. uPlot is imperative and sizes itself explicitly,
// so this wrapper owns the instance lifecycle and re-sizes it from a
// ResizeObserver on the container.

interface ChartProps {
  points: Point[];
  // Formats the y axis ticks and the cursor legend value.
  format?: (v: number) => string;
  height?: number;
  color?: string;
}

const defaultFormat = (v: number) => (Math.abs(v) >= 100 ? v.toFixed(0) : v.toFixed(2));

export function Chart({
  points,
  format = defaultFormat,
  height = 180,
  color = "#34d399",
}: ChartProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const plotRef = useRef<uPlot | null>(null);
  // Keep the latest formatter in a ref: uPlot captures it once at construction,
  // and rebuilding the whole plot just because a prop closure changed identity
  // would drop the user's cursor position on every render.
  const formatRef = useRef(format);
  formatRef.current = format;

  // Create the plot once, and destroy it on unmount.
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const plot = new uPlot(
      {
        width: el.clientWidth || 600,
        height,
        legend: { show: false },
        cursor: { y: false },
        scales: { x: { time: true } },
        axes: [
          {
            stroke: "#8b93a7",
            grid: { stroke: "rgba(255,255,255,0.06)" },
            ticks: { stroke: "rgba(255,255,255,0.12)" },
          },
          {
            stroke: "#8b93a7",
            grid: { stroke: "rgba(255,255,255,0.06)" },
            ticks: { stroke: "rgba(255,255,255,0.12)" },
            values: (_u, splits) => splits.map((v) => formatRef.current(v)),
          },
        ],
        series: [
          {},
          {
            stroke: color,
            width: 2,
            fill: `${color}20`,
            value: (_u, v) => (v === null ? "—" : formatRef.current(v)),
          },
        ],
      },
      [[], []],
      el,
    );
    plotRef.current = plot;

    const ro = new ResizeObserver(() => {
      plot.setSize({ width: el.clientWidth, height });
    });
    ro.observe(el);

    return () => {
      ro.disconnect();
      plot.destroy();
      plotRef.current = null;
    };
  }, [height, color]);

  // Feed data on every change. uPlot wants columnar arrays: [xs, ys], with x in
  // seconds since the epoch.
  useEffect(() => {
    const plot = plotRef.current;
    if (!plot) return;

    const xs = points.map((p) => new Date(p.time).getTime() / 1000);
    const ys = points.map((p) => p.value);
    plot.setData([xs, ys]);
  }, [points]);

  return <div ref={containerRef} className="w-full" />;
}
