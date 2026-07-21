import { useEffect } from "react";
import { useSearchParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { api, ApiError } from "../lib/api";
import type { Target } from "../lib/types";
import { handleAuthError } from "../auth/RequireAuth";
import { inputCls } from "./ui";

// Every troubleshooting page operates on one target at a time. The selection
// lives in the URL (?target=<id>) so a page can be linked, bookmarked and
// reloaded without losing context, and so switching pages keeps the target.

const PARAM = "target";

// useTargets loads the target list once and shares it across pages through the
// react-query cache.
export function useTargets() {
  const query = useQuery({
    queryKey: ["targets"],
    queryFn: () => api<Target[]>("/targets"),
    retry: (_count, err) => !(err instanceof ApiError && err.status === 401),
  });
  if (query.isError) handleAuthError(query.error);
  return query;
}

// useSelectedTarget returns the target id from the URL, defaulting to the first
// available target once the list loads. The default is written back into the
// URL so the address bar always reflects what is on screen.
export function useSelectedTarget() {
  const [params, setParams] = useSearchParams();
  const targetsQuery = useTargets();
  const targets = targetsQuery.data ?? [];

  const raw = params.get(PARAM);
  const parsed = raw === null ? NaN : Number(raw);
  const fromUrl = targets.some((t) => t.id === parsed) ? parsed : NaN;
  const selected = Number.isNaN(fromUrl) ? (targets[0]?.id ?? null) : fromUrl;

  // Reflect the resolved default (or replace a stale id) in the URL.
  useEffect(() => {
    if (selected === null) return;
    if (raw !== String(selected)) {
      const next = new URLSearchParams(params);
      next.set(PARAM, String(selected));
      setParams(next, { replace: true });
    }
    // params is intentionally omitted: it changes identity on every render, and
    // raw already captures the only part of it this effect depends on.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selected, raw]);

  function select(id: number) {
    const next = new URLSearchParams(params);
    next.set(PARAM, String(id));
    setParams(next);
  }

  return { targetId: selected, targets, targetsQuery, select };
}

interface TargetPickerProps {
  targets: Target[];
  value: number | null;
  onChange: (id: number) => void;
}

export function TargetPicker({ targets, value, onChange }: TargetPickerProps) {
  if (targets.length === 0) return null;

  return (
    <label className="flex items-center gap-2 text-sm">
      <span className="text-white/40">Target</span>
      <select
        className={`${inputCls} w-auto`}
        value={value ?? ""}
        onChange={(e) => onChange(Number(e.target.value))}
      >
        {targets.map((t) => (
          <option key={t.id} value={t.id} className="bg-[#0b0e14]">
            {t.name} ({t.host}:{t.port}/{t.dbname})
          </option>
        ))}
      </select>
    </label>
  );
}

// NoTargets is the shared empty state for every page that needs a target.
export function NoTargets() {
  return (
    <div className="rounded-lg border border-white/10 bg-white/5 p-8 text-center text-white/50">
      No targets configured yet. Add one on the Targets page to start
      monitoring.
    </div>
  );
}
