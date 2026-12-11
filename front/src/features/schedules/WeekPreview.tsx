import { useMemo } from "react";
import type { Event } from "../../lib/api";
import { startOfWeek, weekDays } from "../calendar/week";
import { getDayLayout } from "../calendar/weekLayout";
import {
  formatDayHeader,
  formatHourLabel,
  formatTime,
  toDayKey,
} from "../../lib/format";
import { eventColorClasses } from "../calendar/eventColor";

const HOURS_PER_DAY = 24;
const MIN_PER_HOUR = 60;
const MIN_PER_DAY = HOURS_PER_DAY * MIN_PER_HOUR;
const HOURS = Array.from({ length: HOURS_PER_DAY }, (_, hour) => hour);

interface WeekPreviewProps {
  events: Event[];
  selectedDate: Date;
}

export default function WeekPreview({
  events,
  selectedDate,
}: WeekPreviewProps) {
  const days = useMemo(
    () => weekDays(startOfWeek(selectedDate)),
    [selectedDate],
  );

  const dayLayouts = useMemo(
    () => days.map((day) => getDayLayout(events, day)),
    [events, days],
  );

  return (
    <div className="overflow-auto rounded-lg border border-base-300 bg-base-200 min-w-300">
      <div className="sticky top-0 z-40 grid grid-cols-[5rem_repeat(24,minmax(0,1fr))] border-b border-base-300 bg-base-200">
        <div
          className="sticky left-0 z-10 border-r border-base-300 bg-base-200"
          aria-hidden="true"
        />
        {HOURS.map((hour) => (
          <div
            key={hour}
            className="py-1 text-center text-xs tabular-nums text-base-content/50"
          >
            {formatHourLabel(hour)}
          </div>
        ))}
      </div>
      {days.map((day, dayIndex) => {
        const key = toDayKey(day);
        const layout = dayLayouts[dayIndex];
        const isToday = key === toDayKey(new Date());

        return (
          <div
            key={key}
            className="flex min-h-16 flex-1 border-b border-base-300"
          >
            <div
              className={`sticky left-0 z-30 flex w-20 shrink-0 items-center border-r border-base-300 bg-base-200 px-2 text-xs ${
                isToday ? "font-semibold text-primary" : "text-base-content/70"
              }`}
            >
              {formatDayHeader(day)}
            </div>
            <div className="flex min-w-0 flex-1 flex-col">
              {layout.continuations.length > 0 && (
                <div className="flex h-1/3 shrink-0 flex-col gap-0.5 border-b border-base-300 p-0.5">
                  {layout.continuations.map((block) => (
                    <div
                      key={`${block.event.id}-continuation`}
                      className={`relative z-10 min-h-4 flex-1 overflow-hidden rounded border ${eventColorClasses(block.event.id)} px-1 text-left text-xs`}
                    >
                      <span className="truncate">{block.event.title}</span>
                    </div>
                  ))}
                </div>
              )}
              <div className="relative flex flex-1">
                {HOURS.map((hour) => (
                  <div
                    key={hour}
                    className="h-full flex-1 border-l border-base-300"
                  />
                ))}
                {layout.placed.map((block) => {
                  const left = (block.startMin / MIN_PER_DAY) * 100;
                  const width =
                    ((block.endMin - block.startMin) / MIN_PER_DAY) * 100;
                  const top = (block.lane / block.laneCount) * 100;
                  const height = (1 / block.laneCount) * 100;
                  const rounding = `${block.startsThisDay ? "" : "rounded-l-none"} ${block.endsThisDay ? "" : "rounded-r-none"}`;

                  return (
                    <div
                      key={`${block.event.id}-${block.lane}`}
                      className={`absolute z-10 overflow-hidden rounded border ${eventColorClasses(block.event.id)} px-1 text-left text-xs ${rounding}`}
                      style={{
                        left: `${left}%`,
                        width: `calc(${width}% - 2px)`,
                        top: `${top}%`,
                        height: `calc(${height}% - 2px)`,
                        marginLeft: 1,
                        marginTop: 1,
                      }}
                      title={`${block.event.title} ${formatTime(block.event.starts_at)}`}
                    >
                      <span className="truncate">{block.event.title}</span>
                    </div>
                  );
                })}
              </div>
            </div>
          </div>
        );
      })}
    </div>
  );
}
