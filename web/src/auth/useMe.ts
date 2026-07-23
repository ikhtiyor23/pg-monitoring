import { useQuery } from "@tanstack/react-query";
import { getMe } from "../lib/api";
import type { Role } from "../lib/types";

const rank: Record<Role, number> = { viewer: 1, operator: 2, admin: 3 };

// atLeast reports whether have is min or higher. An undefined role — the state
// before /auth/me resolves — is below everything, so controls stay hidden until
// the answer arrives instead of flashing in and out.
export function atLeast(have: Role | undefined, min: Role): boolean {
  return have !== undefined && rank[have] >= rank[min];
}

// useMe reads the caller's identity from the server. The server enforces roles
// on every request regardless of what this returns; the hook exists so the UI
// does not offer buttons that would come back 403.
export function useMe() {
  const query = useQuery({
    queryKey: ["me"],
    queryFn: getMe,
    staleTime: 60_000,
  });
  const role = query.data?.role;
  return {
    me: query.data,
    role,
    can: (min: Role) => atLeast(role, min),
  };
}
