// Pure recurrence helpers (F13): day-mask round-trip, monthly day parsing,
// occurrence key, human label. No DOM, no fetch — unit testable without the
// framework (PLAYBOOK §4).

export type RecurFreq = "weekly" | "monthly" | "";

// Valid intervals per frequency (PLAN-calendar-schedule-sets.md).
export const RECUR_INTERVAL_MIN = 1;
export const RECUR_INTERVAL_MAX = 3;

export const WEEKDAY_LABELS = [
  "Mon",
  "Tue",
  "Wed",
  "Thu",
  "Fri",
  "Sat",
  "Sun",
] as const;

// Convert stored wire array to a Set for fast membership checks.
export function daysToMask(days: readonly number[]): Set<number> {
  return new Set(days);
}

// Convert a Set back to a sorted wire array (empty stays empty array).
export function maskToDays(mask: Set<number>): number[] {
  return Array.from(mask).sort((a, b) => a - b);
}

// Human label for the recurrence rule (e.g., "Every 2 weeks on Fri · 14:00–17:00").
export function formatRecurrenceLabel(
  freq: RecurFreq,
  interval: number,
  days: readonly number[],
  startTime: string,
  endTime: string,
): string {
  if (freq === "") return "";
  const period =
    freq === "weekly"
      ? interval === 1
        ? "week"
        : interval === 2
          ? "2 weeks"
          : "3 weeks"
      : interval === 1
        ? "month"
        : interval === 2
          ? "2 months"
          : "3 months";
  const dayLabels =
    freq === "weekly"
      ? days.map((d) => WEEKDAY_LABELS[d - 1]).join(", ")
      : days.map(String).join(", ");
  return `Every ${period} on ${dayLabels} · ${startTime}–${endTime}`;
}

// Parse the monthly day-of-month list: "1,15,30" → [1, 15, 30].
// Malformed entries are dropped; duplicates removed; empty returns [].
export function parseMonthlyDays(raw: string): number[] {
  if (!raw.trim()) return [];
  const seen = new Set<number>();
  for (const part of raw.split(",")) {
    const n = Number(part.trim());
    if (Number.isInteger(n) && n >= 1 && n <= 31) seen.add(n);
  }
  return Array.from(seen).sort((a, b) => a - b);
}

// Stable key for an expanded occurrence: "masterId|YYYY-MM-DD".
export function occurrenceKey(masterId: string, date: Date): string {
  const day = `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
  return `${masterId}|${day}`;
}
