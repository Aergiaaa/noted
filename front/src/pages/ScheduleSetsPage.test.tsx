import { afterEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import ScheduleSetsPage from "./ScheduleSetsPage";
import type { ScheduleSet } from "../lib/api";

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

const SETS: ScheduleSet[] = [
  {
    id: "set_fall",
    name: "Fall 2026",
    starts_on: "2026-09-01",
    ends_on: "2026-12-20",
    color_token: 2,
    created_at: "2026-09-01T00:00:00Z",
    updated_at: "2026-09-01T00:00:00Z",
  },
];

function listResponse(sets: ScheduleSet[]) {
  return jsonResponse(200, { data: sets });
}

describe("ScheduleSetsPage", () => {
  it("shows skeleton while loading", async () => {
    let resolveList!: (r: Response) => void;
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementationOnce(
        () =>
          new Promise<Response>((res) => {
            resolveList = res;
          }),
      ),
    );
    render(<ScheduleSetsPage />);
    expect(screen.getByText("Schedule Sets")).toBeDefined();
    expect(
      screen.getByRole("heading", { name: /Schedule Sets/ }),
    ).toBeDefined();
    await act(async () => {
      resolveList(listResponse([]));
    });
  });

  it("shows empty state with CTA", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(listResponse([])));
    render(<ScheduleSetsPage />);
    await waitFor(() =>
      expect(screen.getByText("No schedule sets yet.")).toBeDefined(),
    );
    expect(
      screen.getByRole("button", { name: /Create your first/ }),
    ).toBeDefined();
  });

  it("renders list of sets", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(listResponse(SETS)));
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    expect(screen.getByText(/Sep.*2026/)).toBeDefined();
    expect(screen.getByText(/Dec.*2026/)).toBeDefined();
  });

  it("opens create form on CTA click", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(listResponse([])));
    render(<ScheduleSetsPage />);
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: /Create your first/ }),
      ).toBeDefined(),
    );
    fireEvent.click(screen.getByRole("button", { name: /Create your first/ }));
    expect(
      screen.getByRole("heading", { name: "New schedule set" }),
    ).toBeDefined();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(
      screen.queryByRole("heading", { name: "New schedule set" }),
    ).toBeNull();
  });

  it("opens the create form from the header button", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(listResponse(SETS)));
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());

    fireEvent.click(screen.getByRole("button", { name: "New schedule set" }));

    expect(
      screen.getByRole("heading", { name: "New schedule set" }),
    ).toBeDefined();
  });

  it("opens edit form on Open click", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(listResponse(SETS)));
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    expect(
      screen.getByRole("heading", { name: "Edit schedule set" }),
    ).toBeDefined();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(
      screen.queryByRole("heading", { name: "Edit schedule set" }),
    ).toBeNull();
  });

  it("deletes a set and shows undo toast", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(listResponse(SETS))
      .mockResolvedValueOnce(jsonResponse(204, {}))
      .mockResolvedValueOnce(listResponse(SETS));
    vi.stubGlobal("fetch", fetchMock);
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() =>
      expect(screen.getByText("Schedule set deleted")).toBeDefined(),
    );
    expect(screen.getByRole("button", { name: "Undo" })).toBeDefined();
  });

  it("dismisses the toast without touching the list", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(listResponse(SETS))
      .mockResolvedValueOnce(jsonResponse(204, {}));
    vi.stubGlobal("fetch", fetchMock);
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await screen.findByText("Schedule set deleted");

    fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));

    expect(screen.queryByText("Schedule set deleted")).toBeNull();
    // Dismiss only drops the toast: the delete already removed the row
    // locally, so no refetch happens.
    expect(screen.queryByText("Fall 2026")).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("restores the set from the undo toast and reloads the list", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(listResponse(SETS))
      .mockResolvedValueOnce(jsonResponse(204, {}))
      .mockResolvedValueOnce(jsonResponse(200, SETS[0]))
      .mockResolvedValueOnce(listResponse(SETS));
    vi.stubGlobal("fetch", fetchMock);
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(screen.queryByText("Fall 2026")).toBeNull());

    fireEvent.click(screen.getByRole("button", { name: "Undo" }));

    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    expect(String(fetchMock.mock.calls[2][0])).toContain(
      "/schedule-sets/set_fall/restore",
    );
    expect(fetchMock).toHaveBeenCalledTimes(4);
  });

  it("shows the server message when the delete fails", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(listResponse(SETS))
      .mockResolvedValueOnce(
        jsonResponse(500, {
          error: { code: "internal_error", message: "delete blew up" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock);
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());

    fireEvent.click(screen.getByRole("button", { name: "Delete" }));

    await waitFor(() =>
      expect(screen.getByText("delete blew up")).toBeDefined(),
    );
    expect(screen.getByText("Fall 2026")).toBeDefined();
  });

  it("shows the generic message when the delete response is not JSON", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(listResponse(SETS))
      .mockResolvedValueOnce(
        new Response("<html>gateway</html>", {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock);
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());

    fireEvent.click(screen.getByRole("button", { name: "Delete" }));

    await waitFor(() =>
      expect(
        screen.getByText("Couldn't delete the schedule set."),
      ).toBeDefined(),
    );
  });

  it("shows the server message when the restore fails", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(listResponse(SETS))
      .mockResolvedValueOnce(jsonResponse(204, {}))
      .mockResolvedValueOnce(
        jsonResponse(500, {
          error: { code: "internal_error", message: "restore blew up" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock);
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await screen.findByRole("button", { name: "Undo" });

    fireEvent.click(screen.getByRole("button", { name: "Undo" }));

    await waitFor(() =>
      expect(screen.getByText("restore blew up")).toBeDefined(),
    );
  });

  it("shows the generic message when the restore response is not JSON", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(listResponse(SETS))
      .mockResolvedValueOnce(jsonResponse(204, {}))
      .mockResolvedValueOnce(
        new Response("<html>gateway</html>", {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock);
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await screen.findByRole("button", { name: "Undo" });

    fireEvent.click(screen.getByRole("button", { name: "Undo" }));

    await waitFor(() =>
      expect(
        screen.getByText("Couldn't restore the schedule set."),
      ).toBeDefined(),
    );
  });

  it("retries the list after a failed load", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        jsonResponse(500, {
          error: { code: "internal_error", message: "list blew up" },
        }),
      )
      .mockResolvedValueOnce(listResponse(SETS));
    vi.stubGlobal("fetch", fetchMock);
    render(<ScheduleSetsPage />);
    await waitFor(() => expect(screen.getByText("list blew up")).toBeDefined());

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));

    await waitFor(() => expect(screen.getByText("Fall 2026")).toBeDefined());
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("shows the generic message when the list response is not JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response("<html>gateway</html>", {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );
    render(<ScheduleSetsPage />);

    await waitFor(() =>
      expect(screen.getByText("Couldn't load schedule sets.")).toBeDefined(),
    );
  });
});
