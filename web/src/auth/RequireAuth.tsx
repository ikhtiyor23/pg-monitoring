import { Navigate, Outlet } from "react-router-dom";
import { getToken, setToken, ApiError } from "../lib/api";

// Guards protected routes. If there is no token, bounce to /login.
export function RequireAuth() {
  if (!getToken()) {
    return <Navigate to="/login" replace />;
  }
  return <Outlet />;
}

// Shared 401 handling. Any page query/mutation can funnel its error through
// here: on an expired/invalid token we clear it and hard-redirect to /login.
// Returns true if it handled an auth error (so callers can bail early).
export function handleAuthError(err: unknown): boolean {
  if (err instanceof ApiError && err.status === 401) {
    setToken(null);
    // Full navigation avoids needing a router hook in non-component code.
    if (window.location.pathname !== "/login") {
      window.location.assign("/login");
    }
    return true;
  }
  return false;
}
