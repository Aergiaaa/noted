import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import type { Event } from "../../lib/api";
import EventForm from "./EventForm";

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

function fetchRouter(saveStatus = 201) {
  return vi.fn().mockImplementation((url: string, init?: RequestInit) => {
    if (init?.method === "PATCH" || init?.method === "POST") {
      return Promise.resolve(jsonResponse(saveStatus, {}));
    }
    if (url.includes("/schedule-sets")) {
      return Promise.resolve(jsonResponse(200, { data: [SET] }));
    }
    if (url.includes("/tasks")) {
      return Promise.resolve(
        jsonResponse(200, {
          data: [
            {
              id: "t1",
              title: "Buy keyboard",
              status: "open",
              due_date: null,
              event_id: null,
              note_id: null,
              completed_at: null,
            },
          ],
        }),
      );
    }
    if (url.includes("/notes")) {
      return Promise.resolve(
        jsonResponse(200, {
          data: [{ id: "n9", title: "Groceries", body_md: "", pinned: false }],
        }),
      );
    }
    return Promise.resolve(jsonResponse(200, { data: [] }));
  });
}

const EVENT: Event = {
  id: "e1",
  title: "Dentist",
  starts_at: new Date(2026, 9, 15, 9, 0).toISOString(),
  ends_at: new Date(2026, 9, 15, 10, 0).toISOString(),
  description: null,
  note_id: "n9",
};

const SET = {
  id: "set_fall",
  name: "Fall 2026",
  starts_on: "2026-09-01",
  ends_on: "2026-12-20",
  color_token: 2,
  created_at: "2026-09-01T00:00:00Z",
  updated_at: "2026-09-01T00:00:00Z",
};

// A stored event inside a set: the recurrence section opens for it, so its
// rule fields travel back out on PATCH.
const RECUR_EVENT: Event = {
  ...EVENT,
  schedule_set_id: SET.id,
  recur_freq: "weekly",
  recur_interval: 2,
  recur_days: [5],
  recur_start_time: "14:00",
  recur_end_time: "17:00",
  master_event_id: null,
  occurrence_date: null,
};

function renderForm(event: Event | null) {
  const onClose = vi.fn();
  const onSaved = vi.fn();
  const onDeleted = vi.fn();
  const view = render(
    <EventForm
      event={event}
      defaultStart={new Date(2026, 9, 15, 9, 0)}
      onClose={onClose}
      onSaved={onSaved}
      onDeleted={onDeleted}
    />,
  );
  return { ...view, onClose, onSaved, onDeleted };
}

// The recurrence window is TimeInput comboboxes: commit a value through the
// same focus-type-blur path a person uses.
function setRecurrenceTime(label: string, value: string) {
  const input = screen.getByLabelText(label) as HTMLInputElement;
  fireEvent.change(input, { target: { value } });
  fireEvent.blur(input);
}

function savedBody(fetchMock: ReturnType<typeof vi.fn>, method: string) {
  const call = fetchMock.mock.calls.find(
    (c) => (c[1] as RequestInit)?.method === method,
  );
  return JSON.parse((call![1] as { body: string }).body) as Record<
    string,
    unknown
  >;
}

// Same form, but pinned inside a schedule set so the recurrence rules apply.
function renderInSet(event: Event | null) {
  const onClose = vi.fn();
  const onSaved = vi.fn();
  const view = render(
    <EventForm
      event={event}
      defaultStart={new Date(2026, 9, 15, 9, 0)}
      onClose={onClose}
      onSaved={onSaved}
      scheduleSetId={SET.id}
    />,
  );
  return { ...view, onClose, onSaved };
}

function pickRange() {
  fireEvent.change(screen.getByLabelText("Starts hour"), {
    target: { value: "09" },
  });
  fireEvent.blur(screen.getByLabelText("Starts hour"));
  fireEvent.change(screen.getByLabelText("Starts minute"), {
    target: { value: "00" },
  });
  fireEvent.blur(screen.getByLabelText("Starts minute"));
  fireEvent.change(screen.getByLabelText("Ends hour"), {
    target: { value: "10" },
  });
  fireEvent.blur(screen.getByLabelText("Ends hour"));
  fireEvent.change(screen.getByLabelText("Ends minute"), {
    target: { value: "00" },
  });
  fireEvent.blur(screen.getByLabelText("Ends minute"));
}

describe("EventForm", () => {
  it("offers only existing notes in the note picker", async () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderForm(null);

    await waitFor(() =>
      expect(screen.getByRole("option", { name: "Groceries" })).toBeDefined(),
    );
    // The note picker shows "None" as the empty placeholder (not "Link…" because value is null).
    const noteSelect = screen.getByRole("combobox", {
      name: "Note",
    }) as HTMLSelectElement;
    const noneOption = noteSelect.querySelector('option[value=""]');
    expect(noneOption?.textContent).toBe("None");
  });

  it("inserts a mention token into the description at the caret", async () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderForm(null);

    const area = screen.getByLabelText("Description") as HTMLTextAreaElement;
    fireEvent.change(area, { target: { value: "Meet  now" } });
    area.setSelectionRange(5, 5);
    fireEvent.click(screen.getByRole("button", { name: "Mention" }));
    await screen.findByRole("option", { name: "Buy keyboard" });
    fireEvent.change(screen.getByLabelText("Insert mention"), {
      target: { value: "task:t1" },
    });

    expect(area.value).toBe("Meet @[task:t1] now");
    expect(area.selectionStart).toBe(5 + "@[task:t1]".length);
  });

  it("omits an empty note_id on create", async () => {
    const fetchMock = fetchRouter();
    vi.stubGlobal("fetch", fetchMock);
    renderForm(null);

    await waitFor(() =>
      expect(screen.getByRole("option", { name: "Groceries" })).toBeDefined(),
    );
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "X" },
    });
    pickRange();
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const post = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "POST",
      );
      expect(post).toBeDefined();
    });
    const post = fetchMock.mock.calls.find(
      (call) => (call[1] as RequestInit)?.method === "POST",
    );
    const body = JSON.parse((post![1] as { body: string }).body) as Record<
      string,
      unknown
    >;
    expect("note_id" in body).toBe(false);
  });

  it("sends a picked note_id on create", async () => {
    const fetchMock = fetchRouter();
    vi.stubGlobal("fetch", fetchMock);
    renderForm(null);

    await waitFor(() =>
      expect(screen.getByRole("option", { name: "Groceries" })).toBeDefined(),
    );
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "X" },
    });
    fireEvent.change(screen.getByLabelText("Note"), {
      target: { value: "n9" },
    });
    pickRange();
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const post = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "POST",
      );
      expect(post).toBeDefined();
    });
    const post = fetchMock.mock.calls.find(
      (call) => (call[1] as RequestInit)?.method === "POST",
    );
    const body = JSON.parse((post![1] as { body: string }).body) as Record<
      string,
      unknown
    >;
    expect(body.note_id).toBe("n9");
  });

  it("PATCHes a cleared note as an empty string", async () => {
    const fetchMock = fetchRouter(200);
    vi.stubGlobal("fetch", fetchMock);
    renderForm(EVENT);

    await waitFor(() =>
      expect(screen.getByRole("option", { name: "Groceries" })).toBeDefined(),
    );
    expect((screen.getByLabelText("Note") as HTMLSelectElement).value).toBe(
      "n9",
    );

    fireEvent.change(screen.getByLabelText("Note"), {
      target: { value: "" },
    });
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Dentist 2" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const patch = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "PATCH",
      );
      expect(patch).toBeDefined();
    });
    const patch = fetchMock.mock.calls.find(
      (call) => (call[1] as RequestInit)?.method === "PATCH",
    );
    expect(patch?.[0]).toBe("/api/events/e1");
    const body = JSON.parse((patch![1] as { body: string }).body) as Record<
      string,
      unknown
    >;
    expect(body.note_id).toBe("");
  });

  it("keeps a stored note_id untouched when the picker is not changed", async () => {
    const fetchMock = fetchRouter(200);
    vi.stubGlobal("fetch", fetchMock);
    renderForm(EVENT);

    await waitFor(() =>
      expect(screen.getByRole("option", { name: "Groceries" })).toBeDefined(),
    );
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Dentist 2" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const patch = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "PATCH",
      );
      expect(patch).toBeDefined();
    });
    const patch = fetchMock.mock.calls.find(
      (call) => (call[1] as RequestInit)?.method === "PATCH",
    );
    const body = JSON.parse((patch![1] as { body: string }).body) as Record<
      string,
      unknown
    >;
    expect(body.note_id).toBe("n9");
  });

  it("requires a recurrence day when the event sits in a set", async () => {
    const fetchMock = fetchRouter();
    vi.stubGlobal("fetch", fetchMock);
    renderInSet(null);
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Calc 2" },
    });

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    expect(
      screen.getByText("At least one recurrence day required."),
    ).toBeDefined();
    expect(
      fetchMock.mock.calls.some(
        (call) => (call[1] as RequestInit)?.method === "POST",
      ),
    ).toBe(false);
  });

  it("rejects a malformed recurrence start time", async () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderInSet({ ...RECUR_EVENT, recur_start_time: "9" });
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Calc 2" },
    });

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    expect(
      screen.getByText("Recurrence start/end time required."),
    ).toBeDefined();
  });

  it("rejects a malformed recurrence end time", async () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderInSet({ ...RECUR_EVENT, recur_end_time: "10" });
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Calc 2" },
    });

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    expect(
      screen.getByText("Recurrence start/end time required."),
    ).toBeDefined();
  });

  it("rejects a recurrence window that ends before it starts", async () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderInSet({
      ...RECUR_EVENT,
      recur_start_time: "17:00",
      recur_end_time: "14:00",
    });
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Calc 2" },
    });

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    expect(
      screen.getByText("Recurrence end time must be after start time."),
    ).toBeDefined();
  });

  it("sends the recurrence rule when the event is created inside a set", async () => {
    const fetchMock = fetchRouter();
    vi.stubGlobal("fetch", fetchMock);
    renderInSet(null);
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Calc 2" },
    });
    fireEvent.change(screen.getByLabelText("Repeat"), {
      target: { value: "weekly" },
    });
    fireEvent.change(screen.getByLabelText("Every"), {
      target: { value: "2" },
    });
    // Fri first, then Mon: the day list lands unsorted and gets normalized.
    fireEvent.click(screen.getByRole("checkbox", { name: "Fri" }));
    fireEvent.click(screen.getByRole("checkbox", { name: "Mon" }));
    fireEvent.click(screen.getByRole("checkbox", { name: "Mon" }));
    setRecurrenceTime("Recurrence start hour", "14");
    setRecurrenceTime("Recurrence start minute", "30");
    setRecurrenceTime("Recurrence end hour", "17");
    setRecurrenceTime("Recurrence end minute", "45");

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const post = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "POST",
      );
      expect(post).toBeDefined();
    });
    const body = savedBody(fetchMock, "POST");
    expect(body.schedule_set_id).toBe(SET.id);
    expect(body.recur_freq).toBe("weekly");
    expect(body.recur_interval).toBe(2);
    expect(body.recur_days).toEqual([5]);
    expect(body.recur_start_time).toBe("14:30");
    expect(body.recur_end_time).toBe("17:45");
  });

  it("offers day-of-month picking for a monthly rule", async () => {
    const fetchMock = fetchRouter();
    vi.stubGlobal("fetch", fetchMock);
    renderInSet(null);
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Rent" },
    });
    fireEvent.change(screen.getByLabelText("Repeat"), {
      target: { value: "monthly" },
    });

    fireEvent.click(screen.getByRole("checkbox", { name: "1" }));
    fireEvent.click(screen.getByRole("checkbox", { name: "15" }));
    fireEvent.click(screen.getByRole("checkbox", { name: "15" }));

    expect(
      (screen.getByRole("checkbox", { name: "1" }) as HTMLInputElement).checked,
    ).toBe(true);
    expect(
      (screen.getByRole("checkbox", { name: "15" }) as HTMLInputElement)
        .checked,
    ).toBe(false);

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const post = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "POST",
      );
      expect(post).toBeDefined();
    });
    const body = savedBody(fetchMock, "POST");
    expect(body.recur_freq).toBe("monthly");
    expect(body.recur_days).toEqual([1]);
  });

  it("sends the stored recurrence rule back on PATCH", async () => {
    const fetchMock = fetchRouter(200);
    vi.stubGlobal("fetch", fetchMock);
    renderInSet(RECUR_EVENT);
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Calc 2 review" },
    });

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const patch = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "PATCH",
      );
      expect(patch).toBeDefined();
    });
    const body = savedBody(fetchMock, "PATCH");
    expect(body.schedule_set_id).toBe(SET.id);
    expect(body.recur_freq).toBe("weekly");
    expect(body.recur_interval).toBe(2);
    expect(body.recur_days).toEqual([5]);
    expect(body.recur_start_time).toBe("14:00");
    expect(body.recur_end_time).toBe("17:00");
  });

  it("sorts unsorted stored recurrence days before saving", async () => {
    const fetchMock = fetchRouter(200);
    vi.stubGlobal("fetch", fetchMock);
    renderInSet({ ...RECUR_EVENT, recur_days: [5, 1] });
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Calc 2" },
    });

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const patch = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "PATCH",
      );
      expect(patch).toBeDefined();
    });
    expect(savedBody(fetchMock, "PATCH").recur_days).toEqual([1, 5]);
  });

  it("drops duplicate stored recurrence days before saving", async () => {
    const fetchMock = fetchRouter(200);
    vi.stubGlobal("fetch", fetchMock);
    renderInSet({ ...RECUR_EVENT, recur_days: [5, 5, 1] });
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Calc 2" },
    });

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const patch = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "PATCH",
      );
      expect(patch).toBeDefined();
    });
    expect(savedBody(fetchMock, "PATCH").recur_days).toEqual([1, 5]);
  });

  it("shows only one start/end time pair while a recurrence rule is active", async () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderInSet(null);
    // No rule yet: the main Starts/Ends times govern the singular event.
    expect(screen.getByLabelText("Starts hour")).toBeDefined();

    fireEvent.change(screen.getByLabelText("Repeat"), {
      target: { value: "weekly" },
    });

    // Rule active: the recurrence window replaces the main clock pair.
    expect(screen.queryByLabelText("Starts hour")).toBeNull();
    expect(screen.queryByLabelText("Ends minute")).toBeNull();
    expect(screen.getByLabelText("Recurrence start hour")).toBeDefined();
    expect(screen.getByLabelText("Recurrence end minute")).toBeDefined();

    fireEvent.change(screen.getByLabelText("Repeat"), {
      target: { value: "" },
    });

    expect(screen.getByLabelText("Starts hour")).toBeDefined();
    expect(screen.queryByLabelText("Recurrence start hour")).toBeNull();
  });

  it("sends the recurrence window as the master clock on create", async () => {
    const fetchMock = fetchRouter();
    vi.stubGlobal("fetch", fetchMock);
    renderInSet(null);
    fireEvent.change(screen.getByLabelText("Title"), {
      target: { value: "Calc 2" },
    });
    fireEvent.change(screen.getByLabelText("Repeat"), {
      target: { value: "weekly" },
    });
    fireEvent.click(screen.getByRole("checkbox", { name: "Fri" }));
    setRecurrenceTime("Recurrence start hour", "14");
    setRecurrenceTime("Recurrence end hour", "17");

    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const post = fetchMock.mock.calls.find(
        (call) => (call[1] as RequestInit)?.method === "POST",
      );
      expect(post).toBeDefined();
    });
    const body = savedBody(fetchMock, "POST");
    expect(body.recur_start_time).toBe("14:00");
    expect(body.recur_end_time).toBe("17:00");
    // The stored master row opens at the first occurrence's window.
    expect(new Date(body.starts_at as string).getHours()).toBe(14);
    expect(new Date(body.ends_at as string).getHours()).toBe(17);
  });
});
