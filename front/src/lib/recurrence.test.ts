import { describe, expect, it } from "vitest";
import {
  daysToMask,
  maskToDays,
  formatRecurrenceLabel,
  parseMonthlyDays,
  occurrenceKey,
  RECUR_INTERVAL_MIN,
  RECUR_INTERVAL_MAX,
} from "./recurrence";

describe("lib/recurrence", () => {
  it("converts day array to mask and back", () => {
    const mask = daysToMask([1, 3, 5]);
    expect(mask.size).toBe(3);
    expect(maskToDays(mask)).toEqual([1, 3, 5]);
  });

  it("handles empty array", () => {
    const mask = daysToMask([]);
    expect(mask.size).toBe(0);
    expect(maskToDays(mask)).toEqual([]);
  });

  it("formats weekly recurrence label", () => {
    expect(formatRecurrenceLabel("weekly", 1, [5], "14:00", "17:00")).toBe(
      "Every week on Fri · 14:00–17:00",
    );
    expect(formatRecurrenceLabel("weekly", 2, [1, 5], "09:00", "10:30")).toBe(
      "Every 2 weeks on Mon, Fri · 09:00–10:30",
    );
    expect(formatRecurrenceLabel("weekly", 3, [3], "14:00", "15:00")).toBe(
      "Every 3 weeks on Wed · 14:00–15:00",
    );
  });

  it("formats monthly recurrence label", () => {
    expect(formatRecurrenceLabel("monthly", 1, [1], "09:00", "10:00")).toBe(
      "Every month on 1 · 09:00–10:00",
    );
    expect(formatRecurrenceLabel("monthly", 2, [1, 15], "09:00", "10:00")).toBe(
      "Every 2 months on 1, 15 · 09:00–10:00",
    );
    expect(
      formatRecurrenceLabel("monthly", 3, [1, 15, 30], "09:00", "10:00"),
    ).toBe("Every 3 months on 1, 15, 30 · 09:00–10:00");
  });

  it("returns empty for empty frequency", () => {
    expect(formatRecurrenceLabel("", 1, [], "09:00", "10:00")).toBe("");
  });

  it("parses monthly day list", () => {
    expect(parseMonthlyDays("1,15,30")).toEqual([1, 15, 30]);
    expect(parseMonthlyDays(" 1 , 5 , 10 ")).toEqual([1, 5, 10]);
    expect(parseMonthlyDays("31, 32, 0")).toEqual([31]);
    expect(parseMonthlyDays("")).toEqual([]);
    expect(parseMonthlyDays("   ")).toEqual([]);
  });

  it("creates occurrence key", () => {
    const date = new Date(2026, 9, 15);
    expect(occurrenceKey("master1", date)).toBe("master1|2026-10-15");
  });

  it("has correct interval bounds", () => {
    expect(RECUR_INTERVAL_MIN).toBe(1);
    expect(RECUR_INTERVAL_MAX).toBe(3);
  });
});
