import { afterEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import ScheduleSetDetailPage from "./ScheduleSetDetailPage";
import type { ScheduleSetDetailResponse } from "../lib/api";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function jsonResponse(status: number, body: unknown) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const DETAIL: ScheduleSetDetailResponse = {
  id: "set_fall",
  name: "Fall 2026",
  starts_on: "2026-09-01",
  ends_on: "2026-12-20",
  color_token: 2,
  created_at: "2026-09-01T00:00:00Z",
  updated_at: "2026-09-01T00:00:00Z",
  events: [
    {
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
    },
  ],
};

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/schedules/set_fall"]}>
      <Routes>
        <Route path="/schedules/:id" element={<ScheduleSetDetailPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

const EMPTY_DETAIL: ScheduleSetDetailResponse = { ...DETAIL, events: [] };

// A virtual occurrence carries a description and an occurrence date, which
// the plain master event above does not.
const OCCURRENCE: ScheduleSetDetailResponse = {
  ...DETAIL,
  color_token: 99,
  events: [
    {
      id: "e2",
      title: "Physics",
      starts_at: "2026-09-07T09:00:00Z",
      ends_at: "2026-09-07T10:30:00Z",
      description: "Bring the lab coat.",
      note_id: null,
      schedule_set_id: "set_fall",
      recur_freq: "weekly",
      recur_interval: 1,
      recur_days: [1],
      recur_start_time: "09:00",
      recur_end_time: "10:30",
      master_event_id: null,
      occurrence_date: "2026-09-14",
    },
  ],
};

// Serves the detail for any /schedule-sets/<id> read and empty catalogs for
// the pickers EventForm mounts.
function detailFetcher(detail: ScheduleSetDetailResponse) {
  return vi.fn((input: unknown) => {
    const url = String(input);
    if (url.includes("/schedule-sets/")) {
      return Promise.resolve(jsonResponse(200, detail));
    }
    return Promise.resolve(jsonResponse(200, { data: [] }));
  });
}

describe("ScheduleSetDetailPage", () => {
  it("shows skeleton while loading", async () => {
    let resolveDetail!: (r: Response) => void;
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementationOnce(
        () =>
          new Promise<Response>((res) => {
            resolveDetail = res;
          }),
      ),
    );
    renderPage();
    expect(screen.getByRole("status")).toBeDefined();
    await act(async () => {
      resolveDetail(jsonResponse(200, DETAIL));
    });
  });

  it("shows error state on load failure", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(
        jsonResponse(500, {
          error: { code: "internal_error", message: "boom" },
        }),
      ),
    );
    renderPage();
    await waitFor(() => expect(screen.getByText("boom")).toBeDefined());
  });

  it("renders the set detail with events", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(jsonResponse(200, DETAIL)),
    );
    renderPage();
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    await waitFor(() =>
      expect(screen.getByText(/Sep.*2026 – .*Dec.*2026/)).toBeDefined(),
    );
    await waitFor(() => expect(screen.getByText("Calc 2")).toBeDefined());
    await waitFor(() => expect(screen.getByText("weekly")).toBeDefined());
  });

  it("opens edit form when Edit set is clicked", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(jsonResponse(200, DETAIL)),
    );
    renderPage();
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    fireEvent.click(screen.getByRole("button", { name: "Edit set" }));
    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: "Edit schedule set" }),
      ).toBeDefined(),
    );
  });

  it("opens create event form when Add Event is clicked", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(jsonResponse(200, DETAIL)),
    );
    renderPage();
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    fireEvent.click(screen.getByRole("button", { name: "+ Add Event" }));
    await waitFor(() =>
      expect(screen.getByRole("heading", { name: "New event" })).toBeDefined(),
    );
  });

  it("shows week preview when events exist", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(jsonResponse(200, DETAIL)),
    );
    renderPage();
    await waitFor(() => expect(screen.getByText("Week preview")).toBeDefined());
    await waitFor(() => expect(screen.getByText("Calc 2")).toBeDefined());
  });

  it("never fetches when the route carries no id", () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    render(
      <MemoryRouter initialEntries={["/schedules"]}>
        <Routes>
          <Route path="/schedules" element={<ScheduleSetDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );

    expect(screen.getByRole("status")).toBeDefined();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("ignores a detail that lands after unmount", async () => {
    let resolveDetail!: (r: Response) => void;
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementationOnce(
        () =>
          new Promise<Response>((res) => {
            resolveDetail = res;
          }),
      ),
    );
    const { unmount, container } = renderPage();
    unmount();

    await act(async () => {
      resolveDetail(jsonResponse(200, DETAIL));
    });
    expect(container.textContent).toBe("");
  });

  it("ignores a failure that lands after unmount", async () => {
    let failDetail!: (err: unknown) => void;
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementationOnce(
        () =>
          new Promise<Response>((_res, reject) => {
            failDetail = reject;
          }),
      ),
    );
    const { unmount, container } = renderPage();
    unmount();

    await act(async () => {
      failDetail(new Error("too late"));
    });
    expect(container.textContent).toBe("");
  });

  it("falls back to the generic message when the body is not JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response("<html>gateway</html>", {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );
    renderPage();

    await waitFor(() =>
      expect(screen.getByText("Couldn't load the schedule set.")).toBeDefined(),
    );
  });

  it("reloads the detail when Retry is clicked after a failure", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        jsonResponse(500, {
          error: { code: "internal_error", message: "boom" },
        }),
      )
      .mockResolvedValueOnce(jsonResponse(200, DETAIL));
    vi.stubGlobal("fetch", fetchMock);
    renderPage();
    await waitFor(() => expect(screen.getByText("boom")).toBeDefined());

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));

    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("offers the first-event CTA on an empty set and closes the form again", async () => {
    vi.stubGlobal("fetch", detailFetcher(EMPTY_DETAIL));
    renderPage();
    await screen.findByText("No events in this set yet.");

    fireEvent.click(
      screen.getByRole("button", { name: "Add your first event" }),
    );
    await screen.findByRole("heading", { name: "New event" });

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("heading", { name: "New event" })).toBeNull();
    expect(screen.getByText("No events in this set yet.")).toBeDefined();
  });

  it("closes the edit-set dialog from its Cancel button", async () => {
    vi.stubGlobal("fetch", detailFetcher(DETAIL));
    renderPage();
    await screen.findByText("Fall 2026");

    fireEvent.click(screen.getByRole("button", { name: "Edit set" }));
    await screen.findByRole("heading", { name: "Edit schedule set" });

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(
      screen.queryByRole("heading", { name: "Edit schedule set" }),
    ).toBeNull();
  });

  it("renders the occurrence date and description of a virtual occurrence", async () => {
    vi.stubGlobal("fetch", detailFetcher(OCCURRENCE));
    renderPage();
    await screen.findByText("Physics");

    expect(screen.getByText(/· on 2026-09-14/)).toBeDefined();
    expect(screen.getByText("Bring the lab coat.")).toBeDefined();
  });

  it("falls back to the first palette color for an unknown token", async () => {
    vi.stubGlobal("fetch", detailFetcher(OCCURRENCE));
    const { container } = render(
      <MemoryRouter initialEntries={["/schedules/set_fall"]}>
        <Routes>
          <Route path="/schedules/:id" element={<ScheduleSetDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );
    await screen.findByText("Physics");

    const dot = container.querySelector("span.h-4") as HTMLElement;
    expect(dot.className).toContain("bg-primary");
  });
});
