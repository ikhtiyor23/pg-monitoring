import { useQuery } from "@tanstack/react-query";
import { getHealth } from "../lib/api";

export function HealthBadge() {
  const { data, isError } = useQuery({
    queryKey: ["health"],
    queryFn: getHealth,
    refetchInterval: 10_000,
  });

  const ok = !isError && data?.status === "ok";
  return (
    <div className="flex items-center gap-2 text-xs text-white/50">
      <span
        className={`inline-block h-2 w-2 rounded-full ${
          ok ? "bg-emerald-400" : "bg-rose-500"
        }`}
      />
      API {ok ? "healthy" : "unreachable"}
    </div>
  );
}
