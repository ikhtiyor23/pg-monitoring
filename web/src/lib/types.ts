// Shared API types for the pg-monitoring frontend. These mirror the backend
// contract exactly — keep in sync with the Go handlers.

export interface Target {
  id: number;
  name: string;
  host: string;
  port: number;
  dbname: string;
  username: string;
  sslmode: string;
  scrape_interval_sec: number;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface Health {
  status: string;
  time: string;
}

export interface LoginResponse {
  token: string;
  email: string;
}

export interface TestResult {
  ok: boolean;
  server_version?: string;
  error?: string;
}
