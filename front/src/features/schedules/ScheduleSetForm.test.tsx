import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import ScheduleSetForm from "./ScheduleSetForm";
import type { ScheduleSet } from "../../lib/api";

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
  return vi.fn().mockImplementation((_url: string, init?: RequestInit) => {
    if (init?.method === "PATCH" || init?.method === "POST") {
      return Promise.resolve(
        jsonResponse(saveStatus, {
          id: "set_new",
          name: "New",
          starts_on: "2026-09-01",
          ends_on: "2026-12-20",
          color_token: 0,
          created_at: "",
          updated_at: "",
        }),
      );
    }
    return Promise.resolve(jsonResponse(200, { data: [] }));
  });
}

const EXISTING: ScheduleSet = {
  id: "set_fall",
  name: "Fall 2026",
  starts_on: "2026-09-01",
  ends_on: "2026-12-20",
  color_token: 2,
  created_at: "2026-09-01T00:00:00Z",
  updated_at: "2026-09-01T00:00:00Z",
};

// Stored range that fails validation on save (ends before starts).
const BAD_RANGE: ScheduleSet = {
  ...EXISTING,
  ends_on: "2026-08-01",
};

function renderForm(set: ScheduleSet | null) {
  const onClose = vi.fn();
  const onSaved = vi.fn();
  return render(
    <ScheduleSetForm set={set} onClose={onClose} onSaved={onSaved} />,
  );
}

// Drive a DatePicker the way a user would: open the panel, click the day in
// cally's shadow DOM, close it via the trigger.
async function pickDay(label: string, day: string) {
  const trigger = screen.getByLabelText(label);
  fireEvent.click(trigger);
  const host = document.querySelector(
    '[data-testid="picker-panel"] calendar-date',
  ) as HTMLElement;
  await waitFor(() =>
    expect(
      host.shadowRoot?.querySelectorAll("button").length ?? 0,
    ).toBeGreaterThan(0),
  );
  const month = host.querySelector("calendar-month") as HTMLElement;
  const button = Array.from(
    month.shadowRoot?.querySelectorAll("button") ?? [],
  ).find((b) => b.textContent === day);
  fireEvent.click(button as HTMLElement);
  fireEvent.click(trigger);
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

describe("ScheduleSetForm", () => {
  it("renders create form with defaults", () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderForm(null);
    expect(
      screen.getByRole("heading", { name: "New schedule set" }),
    ).toBeDefined();
    expect((screen.getByLabelText("Name") as HTMLInputElement).value).toBe("");
    // Date fields are DatePicker triggers showing the formatted date, not inputs.
    expect(screen.getByLabelText("Starts on").textContent).toMatch(/\d{4}/);
    expect(screen.getByLabelText("Ends on").textContent).toMatch(/\d{4}/);
    expect(
      screen
        .getByRole("radio", { name: "Color 1" })
        .getAttribute("aria-checked"),
    ).toBe("true");
  });

  it("renders edit form with existing values", () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderForm(EXISTING);
    expect(
      screen.getByRole("heading", { name: "Edit schedule set" }),
    ).toBeDefined();
    expect((screen.getByLabelText("Name") as HTMLInputElement).value).toBe(
      "Fall 2026",
    );
    expect(screen.getByLabelText("Starts on")).toBeDefined();
    expect(screen.getByLabelText("Ends on")).toBeDefined();
    expect(
      screen
        .getByRole("radio", { name: "Color 3" })
        .getAttribute("aria-checked"),
    ).toBe("true");
  });

  it("requires a name", async () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderForm(null);
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(screen.getByText("Name is required.")).toBeDefined();
  });

  it("validates date range", async () => {
    const fetchMock = fetchRouter();
    vi.stubGlobal("fetch", fetchMock);
    renderForm(BAD_RANGE);
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(
        screen.getByText("Ends on must be on or after Starts on."),
      ).toBeDefined(),
    );
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("sends POST on create", async () => {
    const fetchMock = fetchRouter();
    vi.stubGlobal("fetch", fetchMock);
    renderForm(null);
    fireEvent.change(screen.getByLabelText("Name"), {
      target: { value: "Test" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByRole("button", { name: "Saving…" });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("sends PATCH on edit", async () => {
    const fetchMock = fetchRouter(200);
    vi.stubGlobal("fetch", fetchMock);
    renderForm(EXISTING);
    fireEvent.change(screen.getByLabelText("Name"), {
      target: { value: "Fall 2027" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByRole("button", { name: "Saving…" });
    const patchCall = fetchMock.mock.calls.find(
      ([, init]) => (init as RequestInit).method === "PATCH",
    );
    expect(patchCall?.[0]).toBe("/api/schedule-sets/set_fall");
  });

  it("sends date-only values after picking both dates", async () => {
    const fetchMock = fetchRouter(200);
    vi.stubGlobal("fetch", fetchMock);
    renderForm(EXISTING);

    await pickDay("Starts on", "10");
    await pickDay("Ends on", "25");
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(
        fetchMock.mock.calls.some(
          (c) => (c[1] as RequestInit)?.method === "PATCH",
        ),
      ).toBe(true),
    );
    const body = savedBody(fetchMock, "PATCH");
    expect(body.starts_on).toBe("2026-09-10");
    expect(body.ends_on).toBe("2026-12-25");
  });

  it("closes on cancel", () => {
    const onClose = vi.fn();
    vi.stubGlobal("fetch", fetchRouter());
    render(<ScheduleSetForm set={null} onClose={onClose} onSaved={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onClose).toHaveBeenCalled();
  });

  it("moves the color selection to the clicked swatch", () => {
    vi.stubGlobal("fetch", fetchRouter());
    renderForm(EXISTING);

    fireEvent.click(screen.getByRole("radio", { name: "Color 5" }));

    expect(
      screen
        .getByRole("radio", { name: "Color 5" })
        .getAttribute("aria-checked"),
    ).toBe("true");
    expect(
      screen
        .getByRole("radio", { name: "Color 3" })
        .getAttribute("aria-checked"),
    ).toBe("false");
  });

  it("surfaces the server field errors when the save fails", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        jsonResponse(400, {
          error: {
            code: "validation_error",
            message: "invalid",
            fields: { name: "already taken" },
          },
        }),
      ),
    );
    renderForm(null);

    fireEvent.change(screen.getByLabelText("Name"), {
      target: { value: "Test" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(screen.getByText("name: already taken")).toBeDefined(),
    );
    expect(screen.getByRole("button", { name: "Save" })).toBeDefined();
  });
});
