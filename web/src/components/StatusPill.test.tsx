import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StatusPill } from "./StatusPill";

describe("StatusPill", () => {
  it("renders the status text", () => {
    render(
      <StatusPill
        status={{
          target_id: 1,
          status: "down",
          consecutive_failures: 3,
          last_error: "connection refused",
          last_success_at: null,
          last_attempt_at: "2026-07-21T12:00:00Z",
          next_attempt_at: null,
          server_version_num: 160004,
        }}
      />,
    );
    expect(screen.getByTitle("connection refused")).toHaveTextContent("down ×3");
  });

  it("reports a target the collector has not reached yet", () => {
    render(<StatusPill status={null} />);
    expect(screen.getByText("no data")).toBeInTheDocument();
  });

  it("exposes the last error as a tooltip and the failure count in the label", () => {
    render(
      <StatusPill
        status={{
          target_id: 1,
          status: "degraded",
          consecutive_failures: 2,
          last_error: "statement timeout",
          last_success_at: "2026-07-21T11:59:00Z",
          last_attempt_at: "2026-07-21T12:00:00Z",
          next_attempt_at: null,
          server_version_num: 160004,
        }}
      />,
    );
    // The label is "degraded ×2", so match on the tooltip rather than on a
    // text fragment the suffix breaks up.
    expect(screen.getByTitle("statement timeout")).toHaveTextContent("degraded ×2");
  });

  it("omits the suffix for a healthy target", () => {
    render(
      <StatusPill
        status={{
          target_id: 1,
          status: "up",
          consecutive_failures: 0,
          last_error: "",
          last_success_at: "2026-07-21T12:00:00Z",
          last_attempt_at: "2026-07-21T12:00:00Z",
          next_attempt_at: null,
          server_version_num: 160004,
        }}
      />,
    );
    expect(screen.getByText("up")).toBeInTheDocument();
  });
});
