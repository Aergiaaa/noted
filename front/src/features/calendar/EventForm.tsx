import { useEffect, useRef, useState, type SubmitEvent } from "react";
import { api, errorLines, type Event } from "../../lib/api";
import { toLocalInput } from "../../lib/format";
import { sanitizeBody, sanitizeLine } from "../../lib/sanitize";
import {
  formatRecurrenceLabel,
  RECUR_INTERVAL_MAX,
  RECUR_INTERVAL_MIN,
  type RecurFreq,
} from "../../lib/recurrence";
import Modal from "../../components/ui/Modal";
import DatePicker from "./DatePicker";
import TimeInput from "./TimeInput";
import LinkPicker from "../links/LinkPicker";
import MentionInsert from "../links/MentionInsert";
import { useLinkSources } from "../links/useLinkSources";

const SAVE_FAILED = "Couldn't save the event.";
const TITLE_REQUIRED = "Title is required.";
const ENDS_AFTER_STARTS = "Ends must be after starts.";
const RECUR_TIMES_REQUIRED = "Recurrence start/end time required.";

const EVENT_LINK_SOURCES = ["note", "scheduleSet"] as const;

interface EventFormProps {
  event: Event | null;
  defaultStart: Date;
  onClose: () => void;
  onSaved: () => void;
  onDeleted?: (id: string) => void;
  scheduleSetId?: string | null;
  masterEventId?: string | null;
}

export default function EventForm({
  event,
  defaultStart,
  onClose,
  onSaved,
  onDeleted,
  scheduleSetId,
  masterEventId: propMasterEventId,
}: EventFormProps) {
  const [title, setTitle] = useState(event?.title ?? "");
  const [starts, setStarts] = useState(
    toLocalInput(event?.starts_at ?? defaultStart.toISOString()),
  );
  const [ends, setEnds] = useState(
    toLocalInput(event?.ends_at ?? plusHour(defaultStart).toISOString()),
  );
  const [description, setDescription] = useState(event?.description ?? "");
  const [noteId, setNoteId] = useState<string | null>(event?.note_id ?? null);
  const [setId, setSetId] = useState<string | null>(
    scheduleSetId ?? event?.schedule_set_id ?? null,
  );
  const [recurFreq, setRecurFreq] = useState<RecurFreq>(
    (event?.recur_freq ?? "") as RecurFreq,
  );
  const [recurInterval, setRecurInterval] = useState(
    event?.recur_interval ?? RECUR_INTERVAL_MIN,
  );
  const [recurDays, setRecurDays] = useState<number[]>(event?.recur_days ?? []);
  const [recurStartTime, setRecurStartTime] = useState(
    event?.recur_start_time ?? "09:00",
  );
  const [recurEndTime, setRecurEndTime] = useState(
    event?.recur_end_time ?? "10:00",
  );
  const linkSources = useLinkSources(EVENT_LINK_SOURCES);
  const [errors, setErrors] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const descriptionRef = useRef<HTMLTextAreaElement>(null);

  // Confirming only ever opens in edit mode; "" is a placeholder that can
  // never reach confirmDelete.
  const editId = event?.id ?? "";

  // Show recurrence section only when inside a set and not a detached exception.
  const masterEventId = propMasterEventId ?? event?.master_event_id ?? null;
  const showRecurrence = setId && !masterEventId;
  // One clock at a time: with a rule active, the recurrence window governs
  // every occurrence, so the main Starts/Ends times would be dead inputs.
  const hasRecurrenceRule = Boolean(showRecurrence && recurFreq);

  // Keep recurDays normalized (sorted, unique).
  useEffect(() => {
    if (showRecurrence && recurDays.length > 0) {
      const normalized = Array.from(new Set(recurDays)).sort((a, b) => a - b);
      if (
        normalized.length !== recurDays.length ||
        normalized.some((d, i) => d !== recurDays[i])
      ) {
        setRecurDays(normalized);
      }
    }
  }, [recurDays, showRecurrence]);

  // When clearing frequency, reset the rule details.
  useEffect(() => {
    if (!showRecurrence) {
      setRecurFreq("");
      setRecurInterval(RECUR_INTERVAL_MIN);
      setRecurDays([]);
      setRecurStartTime("09:00");
      setRecurEndTime("10:00");
    }
  }, [showRecurrence]);

  const onSubmit = async (submitEvent: SubmitEvent) => {
    submitEvent.preventDefault();
    if (sanitizeLine(title) === "") {
      setErrors([TITLE_REQUIRED]);
      return;
    }
    if (new Date(ends) <= new Date(starts)) {
      setErrors([ENDS_AFTER_STARTS]);
      return;
    }
    if (showRecurrence) {
      if (recurDays.length === 0) {
        setErrors(["At least one recurrence day required."]);
        return;
      }
      if (
        !/^\d{2}:\d{2}$/.test(recurStartTime) ||
        !/^\d{2}:\d{2}$/.test(recurEndTime)
      ) {
        setErrors([RECUR_TIMES_REQUIRED]);
        return;
      }
      const startMin =
        Number(recurStartTime.slice(0, 2)) * 60 +
        Number(recurStartTime.slice(3));
      const endMin =
        Number(recurEndTime.slice(0, 2)) * 60 + Number(recurEndTime.slice(3));
      if (endMin <= startMin) {
        setErrors(["Recurrence end time must be after start time."]);
        return;
      }
    }

    setErrors([]);
    setSaving(true);
    const trimmed = sanitizeBody(description);
    // With a rule active the recurrence window is the event's clock: the
    // master row opens at its first occurrence, not at the hidden defaults.
    const effectiveStarts = hasRecurrenceRule
      ? `${starts.slice(0, 10)}T${recurStartTime}`
      : starts;
    const effectiveEnds = hasRecurrenceRule
      ? `${ends.slice(0, 10)}T${recurEndTime}`
      : ends;
    const core = {
      title: sanitizeLine(title),
      starts_at: new Date(effectiveStarts).toISOString(),
      ends_at: new Date(effectiveEnds).toISOString(),
      description: trimmed === "" ? undefined : trimmed,
    };
    // Create omits empty links; PATCH always sends them so "" clears
    // (API.md: absent keeps, "" clears).
    const body =
      event === null
        ? {
            ...core,
            ...(noteId !== null ? { note_id: noteId } : {}),
            ...(setId ? { schedule_set_id: setId } : {}),
            ...(showRecurrence
              ? {
                  recur_freq: recurFreq,
                  recur_interval: recurInterval,
                  recur_days: recurDays,
                  recur_start_time: recurStartTime,
                  recur_end_time: recurEndTime,
                }
              : {}),
          }
        : {
            ...core,
            note_id: noteId ?? "",
            schedule_set_id: setId ?? "",
            recur_freq: showRecurrence ? recurFreq : "",
            recur_interval: showRecurrence ? recurInterval : RECUR_INTERVAL_MIN,
            recur_days: showRecurrence ? recurDays : [],
            recur_start_time: showRecurrence ? recurStartTime : "",
            recur_end_time: showRecurrence ? recurEndTime : "",
            master_event_id: masterEventId ?? "",
          };

    try {
      if (event === null) await api("/events", { method: "POST", body });
      else await api(`/events/${event.id}`, { method: "PATCH", body });
      onSaved();
      onClose();
    } catch (err: unknown) {
      setErrors(errorLines(err, SAVE_FAILED));
    } finally {
      setSaving(false);
    }
  };

  const confirmDelete = async (id: string) => {
    setSaving(true);
    try {
      await api(`/events/${id}`, { method: "DELETE" });
      onDeleted?.(id);
      onSaved();
      onClose();
    } catch (err: unknown) {
      setErrors(errorLines(err, SAVE_FAILED));
      setConfirming(false);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal onClose={onClose}>
      <h2 className="text-base font-semibold">
        {event === null ? "New event" : "Edit event"}
      </h2>
      <form className="mt-3 space-y-3" onSubmit={onSubmit} noValidate>
        <label className="block">
          <span className="label-text text-xs uppercase text-base-content/60">
            Title
          </span>
          <input
            className="input input-bordered input-sm mt-1 w-full"
            aria-label="Title"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        </label>
        <div className="block">
          <span className="label-text text-xs uppercase text-base-content/60">
            Starts
          </span>
          <div className="mt-1 flex items-center gap-2">
            <div className="min-w-0 flex-1">
              <DatePicker label="Starts" value={starts} onChange={setStarts} />
            </div>
            {!hasRecurrenceRule && (
              <>
                <TimeInput
                  label="Starts hour"
                  value={starts.slice(11, 13)}
                  max={23}
                  onChange={(hour) =>
                    setStarts(
                      `${starts.slice(0, 10)}T${hour}:${starts.slice(14)}`,
                    )
                  }
                />
                <span
                  aria-hidden="true"
                  className="text-sm text-base-content/60"
                >
                  :
                </span>
                <TimeInput
                  label="Starts minute"
                  value={starts.slice(14, 16)}
                  max={59}
                  onChange={(minute) =>
                    setStarts(
                      `${starts.slice(0, 10)}T${starts.slice(11, 13)}:${minute}`,
                    )
                  }
                />
              </>
            )}
          </div>
        </div>
        <div className="block">
          <span className="label-text text-xs uppercase text-base-content/60">
            Ends
          </span>
          <div className="mt-1 flex items-center gap-2">
            <div className="min-w-0 flex-1">
              <DatePicker label="Ends" value={ends} onChange={setEnds} />
            </div>
            {!hasRecurrenceRule && (
              <>
                <TimeInput
                  label="Ends hour"
                  value={ends.slice(11, 13)}
                  max={23}
                  onChange={(hour) =>
                    setEnds(`${ends.slice(0, 10)}T${hour}:${ends.slice(14)}`)
                  }
                />
                <span
                  aria-hidden="true"
                  className="text-sm text-base-content/60"
                >
                  :
                </span>
                <TimeInput
                  label="Ends minute"
                  value={ends.slice(14, 16)}
                  max={59}
                  onChange={(minute) =>
                    setEnds(
                      `${ends.slice(0, 10)}T${ends.slice(11, 13)}:${minute}`,
                    )
                  }
                />
              </>
            )}
          </div>
        </div>
        <label className="block">
          <span className="label-text text-xs uppercase text-base-content/60">
            Description
          </span>
          <textarea
            className="textarea textarea-bordered mt-1 w-full text-sm"
            aria-label="Description"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            ref={descriptionRef}
          />
        </label>
        <MentionInsert
          text={description}
          onTextChange={setDescription}
          textareaRef={descriptionRef}
        />
        <LinkPicker
          label="Note"
          items={linkSources.notes.map((note) => ({
            id: note.id,
            title: note.title,
          }))}
          value={noteId}
          onChange={setNoteId}
          loading={linkSources.loading}
        />
        <LinkPicker
          label="Schedule set"
          items={linkSources.scheduleSets.map((s) => ({
            id: s.id,
            title: s.name,
          }))}
          value={setId}
          onChange={setSetId}
          loading={linkSources.loading}
        />

        {showRecurrence && (
          <fieldset className="border border-base-300 rounded-lg p-3 space-y-3">
            <legend className="text-xs font-semibold text-base-content/70">
              Recurrence
            </legend>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <span className="label-text text-xs uppercase text-base-content/60">
                  Repeat
                </span>
                <select
                  className="select select-bordered select-sm mt-1 w-full"
                  aria-label="Repeat"
                  value={recurFreq}
                  onChange={(e) => setRecurFreq(e.target.value as RecurFreq)}
                >
                  <option value="">None</option>
                  <option value="weekly">Weekly</option>
                  <option value="monthly">Monthly</option>
                </select>
              </div>
              <div>
                <span className="label-text text-xs uppercase text-base-content/60">
                  Every
                </span>
                <select
                  className="select select-bordered select-sm mt-1 w-full"
                  aria-label="Every"
                  value={recurInterval}
                  onChange={(e) => setRecurInterval(Number(e.target.value))}
                >
                  {Array.from(
                    { length: RECUR_INTERVAL_MAX - RECUR_INTERVAL_MIN + 1 },
                    (_, i) => i + RECUR_INTERVAL_MIN,
                  ).map((n) => (
                    <option key={n} value={n}>
                      {recurFreq === "weekly"
                        ? `${n} week${n > 1 ? "s" : ""}`
                        : `${n} month${n > 1 ? "s" : ""}`}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            {recurFreq === "weekly" && (
              <div className="space-y-1">
                <span className="label-text text-xs uppercase text-base-content/60">
                  On
                </span>
                <div className="flex flex-wrap gap-2">
                  {["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"].map(
                    (label, i) => {
                      const day = i + 1;
                      const checked = recurDays.includes(day);
                      return (
                        <label
                          key={day}
                          className="flex items-center gap-1 cursor-pointer"
                        >
                          <input
                            type="checkbox"
                            className="checkbox checkbox-sm"
                            checked={checked}
                            onChange={() =>
                              setRecurDays((prev) =>
                                checked
                                  ? prev.filter((d) => d !== day)
                                  : [...prev, day],
                              )
                            }
                          />
                          <span className="text-sm">{label}</span>
                        </label>
                      );
                    },
                  )}
                </div>
              </div>
            )}

            {recurFreq === "monthly" && (
              <div className="space-y-1">
                <span className="label-text text-xs uppercase text-base-content/60">
                  Days of month
                </span>
                <div className="flex flex-wrap gap-2">
                  {Array.from({ length: 31 }, (_, i) => i + 1).map((day) => {
                    const checked = recurDays.includes(day);
                    return (
                      <label
                        key={day}
                        className="flex items-center gap-1 cursor-pointer"
                      >
                        <input
                          type="checkbox"
                          className="checkbox checkbox-sm"
                          checked={checked}
                          onChange={() =>
                            setRecurDays((prev) =>
                              checked
                                ? prev.filter((d) => d !== day)
                                : [...prev, day],
                            )
                          }
                        />
                        <span className="text-sm">{day}</span>
                      </label>
                    );
                  })}
                </div>
              </div>
            )}

            {recurFreq && (
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <span className="label-text text-xs uppercase text-base-content/60">
                    Start time
                  </span>
                  <TimeInput
                    label="Recurrence start hour"
                    value={recurStartTime.slice(0, 2)}
                    max={23}
                    onChange={(hour) =>
                      setRecurStartTime(`${hour}:${recurStartTime.slice(3)}`)
                    }
                  />
                  <span
                    aria-hidden="true"
                    className="text-sm text-base-content/60"
                  >
                    :
                  </span>
                  <TimeInput
                    label="Recurrence start minute"
                    value={recurStartTime.slice(3)}
                    max={59}
                    onChange={(minute) =>
                      setRecurStartTime(
                        `${recurStartTime.slice(0, 2)}:${minute}`,
                      )
                    }
                  />
                </div>
                <div>
                  <span className="label-text text-xs uppercase text-base-content/60">
                    End time
                  </span>
                  <TimeInput
                    label="Recurrence end hour"
                    value={recurEndTime.slice(0, 2)}
                    max={23}
                    onChange={(hour) =>
                      setRecurEndTime(`${hour}:${recurEndTime.slice(3)}`)
                    }
                  />
                  <span
                    aria-hidden="true"
                    className="text-sm text-base-content/60"
                  >
                    :
                  </span>
                  <TimeInput
                    label="Recurrence end minute"
                    value={recurEndTime.slice(3)}
                    max={59}
                    onChange={(minute) =>
                      setRecurEndTime(`${recurEndTime.slice(0, 2)}:${minute}`)
                    }
                  />
                </div>
              </div>
            )}

            {recurFreq && (
              <p className="text-xs text-base-content/60">
                {formatRecurrenceLabel(
                  recurFreq,
                  recurInterval,
                  recurDays,
                  recurStartTime,
                  recurEndTime,
                )}
              </p>
            )}
          </fieldset>
        )}

        {errors.length > 0 && (
          <ul className="text-xs text-error" role="alert">
            {errors.map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        )}

        {confirming ? (
          <div className="mt-2 space-y-2 rounded-md border border-base-300 p-3">
            <p className="text-sm">Delete this event?</p>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                className="btn btn-ghost btn-sm"
                onClick={() => setConfirming(false)}
              >
                Keep it
              </button>
              <button
                type="button"
                className="btn btn-error btn-sm"
                onClick={() => confirmDelete(editId)}
              >
                Yes, delete
              </button>
            </div>
          </div>
        ) : (
          <div className="mt-4 flex justify-end gap-2">
            {event !== null && (
              <button
                type="button"
                className="btn btn-error btn-sm"
                onClick={() => setConfirming(true)}
              >
                Delete
              </button>
            )}
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={onClose}
            >
              Cancel
            </button>
            <button
              type="submit"
              className="btn btn-primary btn-sm"
              disabled={saving}
            >
              {saving ? "Saving…" : "Save"}
            </button>
          </div>
        )}
      </form>
    </Modal>
  );
}

function plusHour(instant: Date): Date {
  return new Date(instant.getTime() + 60 * 60 * 1000);
}
