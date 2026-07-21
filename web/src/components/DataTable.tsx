import type { ReactNode } from "react";

// A read-only table with the loading / empty / error states every page needs.
// Pages describe their columns and hand over rows; the component owns the
// chrome so tables stay visually identical across the app.

export interface Column<T> {
  // Stable identity for the column, used as the React key.
  key: string;
  header: string;
  // Right-align numeric columns so digits line up.
  align?: "left" | "right";
  render: (row: T) => ReactNode;
  // Optional full-text tooltip, for cells whose content is truncated.
  title?: (row: T) => string;
  // Extra classes for the cell, e.g. a monospace font for SQL.
  cellClass?: string;
}

interface DataTableProps<T> {
  columns: Column<T>[];
  rows: T[];
  rowKey: (row: T, index: number) => string | number;
  loading?: boolean;
  error?: string | null;
  // Shown when the query succeeded but returned nothing.
  empty?: string;
}

export function DataTable<T>({
  columns,
  rows,
  rowKey,
  loading = false,
  error = null,
  empty = "Nothing to show.",
}: DataTableProps<T>) {
  const span = columns.length;

  return (
    <div className="overflow-x-auto rounded-lg border border-white/10">
      <table className="w-full text-sm">
        <thead>
          <tr className="border-b border-white/10 text-left text-xs uppercase tracking-wide text-white/40">
            {columns.map((c) => (
              <th
                key={c.key}
                className={`px-4 py-3 font-medium ${
                  c.align === "right" ? "text-right" : ""
                }`}
              >
                {c.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {error && (
            <tr>
              <td colSpan={span} className="px-4 py-8 text-center text-rose-300">
                {error}
              </td>
            </tr>
          )}
          {!error && loading && (
            <tr>
              <td colSpan={span} className="px-4 py-8 text-center text-white/40">
                Loading…
              </td>
            </tr>
          )}
          {!error && !loading && rows.length === 0 && (
            <tr>
              <td colSpan={span} className="px-4 py-8 text-center text-white/40">
                {empty}
              </td>
            </tr>
          )}
          {!error &&
            !loading &&
            rows.map((row, i) => (
              <tr
                key={rowKey(row, i)}
                className="border-b border-white/5 last:border-0 align-top"
              >
                {columns.map((c) => (
                  <td
                    key={c.key}
                    title={c.title?.(row)}
                    className={`px-4 py-3 text-white/70 ${
                      c.align === "right" ? "text-right tabular-nums" : ""
                    } ${c.cellClass ?? ""}`}
                  >
                    {c.render(row)}
                  </td>
                ))}
              </tr>
            ))}
        </tbody>
      </table>
    </div>
  );
}
