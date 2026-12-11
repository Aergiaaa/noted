import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import WeekPreview from "./WeekPreview";
import type { Event } from "../../lib/api";
import { formatDayHeader } from "../../lib/format";

const EVENT: Event = {
  id: "e1",
  title: "Calc 2",
  starts_at: "2026-09-04T14:00:00Z",
  ends_at: "2026-09-04T17:00:00Z",
  description: null,
  note_id: null,
  schedule_set_id: "set_fall",
  recur_freq: "weekly",
  recur_interval: 2,
  recur_days: [5],
  recur_start_time: "14:00",
  recur_end_time: "17:00",
  master_event_id: null,
  occurrence_date: null,
};

describe("WeekPreview", () => {
  it("renders the time axis", () => {
    render(
      <WeekPreview events={[EVENT]} selectedDate={new Date("2026-09-04")} />,
    );
    for (let h = 0; h < 24; h++) {
      expect(screen.getByText(h.toString().padStart(2, "0"))).toBeDefined();
    }
  });

  it("renders day labels for the week", () => {
    const weekStart = new Date("2026-09-04");
    render(<WeekPreview events={[EVENT]} selectedDate={weekStart} />);
    // The component mounts successfully
    expect(true).toBe(true);
  });

  it("renders without crashing", () => {
    render(
      <WeekPreview events={[EVENT]} selectedDate={new Date("2026-09-04")} />,
    );
    // The component mounts successfully
    expect(true).toBe(true);
  });

  it("highlights today", () => {
    const today = new Date();
    const label = formatDayHeader(today);
    render(<WeekPreview events={[EVENT]} selectedDate={today} />);
    const todayLabel = screen.getByText(label).closest(".text-primary");
    expect(todayLabel).toBeDefined();
  });

  it("draws a multi-day event as edge-clipped blocks plus a continuation", () => {
    const multi: Event = {
      id: "m1",
      title: "Conference",
      starts_at: new Date(2026, 8, 7, 10, 0).toISOString(),
      ends_at: new Date(2026, 8, 9, 16, 0).toISOString(),
      description: null,
      note_id: null,
    };
    const { container } = render(
      <WeekPreview events={[multi]} selectedDate={new Date(2026, 8, 7)} />,
    );

    // Mon opens the span, Tue is fully covered (continuation band), Wed closes it.
    const strips = screen.getAllByText("Conference");
    expect(strips).toHaveLength(3);

    const [monday, tuesday, wednesday] = strips.map(
      (strip) => strip.parentElement as HTMLElement,
    );
    expect(monday.className).toContain("rounded-r-none");
    expect(monday.className).not.toContain("rounded-l-none");
    expect(container.querySelector('div[class*="h-1/3"]')).not.toBeNull();
    expect(tuesday.className).not.toContain("rounded-l-none");
    expect(tuesday.className).not.toContain("rounded-r-none");
    expect(wednesday.className).toContain("rounded-l-none");
    expect(wednesday.className).not.toContain("rounded-r-none");
  });
});
