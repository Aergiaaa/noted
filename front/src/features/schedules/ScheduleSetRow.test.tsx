import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, fireEvent } from "@testing-library/react";
import ScheduleSetRow from "./ScheduleSetRow";
import type { ScheduleSet } from "../../lib/api";

afterEach(cleanup);

const SET: ScheduleSet = {
  id: "set_fall",
  name: "Fall 2026",
  starts_on: "2026-09-01",
  ends_on: "2026-12-20",
  color_token: 2,
  created_at: "2026-09-01T00:00:00Z",
  updated_at: "2026-09-01T00:00:00Z",
};

function renderRow() {
  const onOpen = vi.fn();
  const onDelete = vi.fn();
  return render(
    <ScheduleSetRow set={SET} onOpen={onOpen} onDelete={onDelete} />,
  );
}

describe("ScheduleSetRow", () => {
  it("renders the set name and date range", () => {
    renderRow();
    expect(screen.getByText("Fall 2026")).toBeDefined();
    // formatDate returns "Tue 1 Sep 2026" for 2026-09-01 and "Sun 20 Dec 2026" for 2026-12-20
    expect(screen.getByText(/Sep.*2026/)).toBeDefined();
    expect(screen.getByText(/Dec.*2026/)).toBeDefined();
  });

  it("shows the color dot", () => {
    renderRow();
    expect(screen.getByTestId("color-dot")).toBeDefined();
  });

  it("falls back to the first palette color for an unknown token", () => {
    const onOpen = vi.fn();
    const onDelete = vi.fn();
    render(
      <ScheduleSetRow
        set={{ ...SET, color_token: 99 }}
        onOpen={onOpen}
        onDelete={onDelete}
      />,
    );
    expect(screen.getByTestId("color-dot").className).toContain("bg-primary");
  });

  it("calls onOpen when Open is clicked", () => {
    const onOpen = vi.fn();
    const onDelete = vi.fn();
    render(<ScheduleSetRow set={SET} onOpen={onOpen} onDelete={onDelete} />);
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    expect(onOpen).toHaveBeenCalledWith(SET);
    expect(onDelete).not.toHaveBeenCalled();
  });

  it("calls onDelete when Delete is clicked", () => {
    const onOpen = vi.fn();
    const onDelete = vi.fn();
    render(<ScheduleSetRow set={SET} onOpen={onOpen} onDelete={onDelete} />);
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    expect(onDelete).toHaveBeenCalledWith("set_fall");
    expect(onOpen).not.toHaveBeenCalled();
  });
});
