// Shared Tailwind class strings. Centralized so every page renders the same
// controls; import these instead of re-typing the utility soup.

export const inputCls =
  "w-full rounded-md border border-white/10 bg-black/30 px-3 py-2 text-sm text-white outline-none focus:border-emerald-400/60";

export const labelCls = "text-xs uppercase tracking-wide text-white/40";

export const btnPrimary =
  "rounded-md bg-emerald-500 px-3 py-1.5 text-sm font-medium text-black transition-colors hover:bg-emerald-400 disabled:opacity-50";

export const btnGhost =
  "rounded-md border border-white/10 px-3 py-1.5 text-sm text-white/70 transition-colors hover:bg-white/5 disabled:opacity-50";

export const btnDanger =
  "rounded-md bg-rose-500 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-rose-400 disabled:opacity-50";

export const cardCls = "rounded-lg border border-white/10 bg-white/5 p-4";

export const pageTitleCls = "text-2xl font-semibold tracking-tight";

// Tab strip used by the pages that group several views (schema, server).
export const tabCls = (active: boolean) =>
  `rounded-md px-3 py-1.5 text-sm transition-colors ${
    active ? "bg-white/10 text-white" : "text-white/60 hover:bg-white/5"
  }`;

// Status pill colouring shared by health checks and session states.
export const pillCls = (tone: "ok" | "warn" | "crit" | "muted") => {
  const tones = {
    ok: "bg-emerald-500/15 text-emerald-300",
    warn: "bg-amber-500/15 text-amber-300",
    crit: "bg-rose-500/15 text-rose-300",
    muted: "bg-white/10 text-white/50",
  } as const;
  return `inline-block rounded-full px-2 py-0.5 text-xs ${tones[tone]}`;
};
