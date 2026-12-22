import { useState } from "react";
import { Link } from "react-router";
import type { ScheduleSet, Event } from "../../lib/api";
import { formatDate, formatTime } from "../../lib/format";
import { eventColorDotClasses } from "../calendar/eventColor";
import ScheduleSetForm from "./ScheduleSetForm";
import EventForm from "../calendar/EventForm";

const PALETTE = [
  "bg-primary",
  "bg-secondary",
  "bg-accent",
  "bg-info",
  "bg-success",
  "bg-warning",
] as const;

interface ScheduleSetDetailProps {
  set: ScheduleSet;
  events: Event[];
  onSaved: () => void;
}

export default function ScheduleSetDetail({
  set,
  events,
  onSaved,
}: ScheduleSetDetailProps) {
  const [form, setForm] = useState<
    { kind: "editSet" } | { kind: "createEvent" } | null
  >(null);

  const colorClass = PALETTE[set.color_token] ?? PALETTE[0];

  return (
    <div className="flex flex-col gap-4">
      <div className="card bg-base-200 border border-base-300">
        <div className="card-body p-4">
          <div className="flex items-center gap-3">
            <span
              className={`inline-block h-4 w-4 shrink-0 rounded ${colorClass}`}
              aria-hidden="true"
            />
            <h2 className="text-lg font-semibold">{set.name}</h2>
          </div>
          <p className="mt-2 text-sm text-base-content/60">
            {formatDate(new Date(set.starts_on))} –{" "}
            {formatDate(new Date(set.ends_on))}
          </p>
        </div>
        <div className="card-actions p-2 border-t border-base-300 flex justify-between">
          <button
            type="button"
            className="btn btn-ghost btn-sm"
            onClick={() => setForm({ kind: "editSet" })}
          >
            Edit set
          </button>
          <button
            type="button"
            className="btn btn-primary btn-sm"
            onClick={() => setForm({ kind: "createEvent" })}
          >
            + Add Event
          </button>
        </div>
      </div>

      {events.length > 0 ? (
        <div className="space-y-2">
          {events.map((event) => (
            <div
              key={event.id}
              className="card bg-base-200 border border-base-300"
            >
              <div className="card-body p-3">
                <div className="flex items-center gap-2">
                  <span
                    className={`inline-block h-2 w-2 shrink-0 rounded-full ${eventColorDotClasses(event.id)}`}
                    aria-hidden="true"
                  />
                  <Link
                    to={`/calendar?event=${event.id}`}
                    className="text-sm font-medium hover:underline truncate"
                  >
                    {event.title}
                  </Link>
                  {event.recur_freq && (
                    <span className="badge badge-info badge-xs ml-auto">
                      {event.recur_freq}
                    </span>
                  )}
                </div>
                <p className="mt-1 text-xs text-base-content/60">
                  {formatTime(event.starts_at)} – {formatTime(event.ends_at)}
                  {event.occurrence_date && ` · on ${event.occurrence_date}`}
                </p>
                {event.description && (
                  <p className="mt-1 text-sm text-base-content/70 line-clamp-2">
                    {event.description}
                  </p>
                )}
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="text-center py-8 text-base-content/50">
          <p>No events in this set yet.</p>
          <button
            type="button"
            className="btn btn-primary btn-sm mt-2"
            onClick={() => setForm({ kind: "createEvent" })}
          >
            Add your first event
          </button>
        </div>
      )}

      {form?.kind === "editSet" && (
        <ScheduleSetForm
          set={set}
          onClose={() => setForm(null)}
          onSaved={onSaved}
        />
      )}
      {form?.kind === "createEvent" && (
        <EventForm
          event={null}
          defaultStart={new Date(set.starts_on + "T09:00:00")}
          onClose={() => setForm(null)}
          onSaved={onSaved}
          scheduleSetId={set.id}
        />
      )}
    </div>
  );
}
