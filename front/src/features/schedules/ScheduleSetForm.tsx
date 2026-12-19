import { useState, type SubmitEvent } from "react";
import { api, errorLines } from "../../lib/api";
import Modal from "../../components/ui/Modal";
import DatePicker from "../calendar/DatePicker";
import { toDayKey } from "../../lib/format";

const SAVE_FAILED = "Couldn't save the schedule set.";
const NAME_REQUIRED = "Name is required.";
const DATE_RANGE = "Ends on must be on or after Starts on.";

const PALETTE = [
  "bg-primary",
  "bg-secondary",
  "bg-accent",
  "bg-info",
  "bg-success",
  "bg-warning",
] as const;

interface ScheduleSetFormProps {
  set: {
    id: string;
    name: string;
    starts_on: string;
    ends_on: string;
    color_token: number;
  } | null;
  onClose: () => void;
  onSaved: () => void;
}

export default function ScheduleSetForm({
  set,
  onClose,
  onSaved,
}: ScheduleSetFormProps) {
  const [name, setName] = useState(set?.name ?? "");
  // Date-only state (YYYY-MM-DD local). DatePicker speaks naive datetimes
  // (YYYY-MM-DDTHH:MM), so the form adapts at its boundary: feed it
  // T00:00 and slice the date back off on change.
  const [startsOn, setStartsOn] = useState(
    set?.starts_on ?? toDayKey(new Date()),
  );
  const [endsOn, setEndsOn] = useState(set?.ends_on ?? toDayKey(new Date()));
  const [colorToken, setColorToken] = useState(set?.color_token ?? 0);
  const [errors, setErrors] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);

  const onSubmit = async (submitEvent: SubmitEvent) => {
    submitEvent.preventDefault();
    if (name.trim() === "") {
      setErrors([NAME_REQUIRED]);
      return;
    }
    if (endsOn < startsOn) {
      setErrors([DATE_RANGE]);
      return;
    }
    setErrors([]);
    setSaving(true);
    try {
      if (set === null) {
        await api("/schedule-sets", {
          method: "POST",
          body: {
            name: name.trim(),
            starts_on: startsOn,
            ends_on: endsOn,
            color_token: colorToken,
          },
        });
      } else {
        await api(`/schedule-sets/${set.id}`, {
          method: "PATCH",
          body: {
            name: name.trim(),
            starts_on: startsOn,
            ends_on: endsOn,
            color_token: colorToken,
          },
        });
      }
      onSaved();
      onClose();
    } catch (err: unknown) {
      setErrors(errorLines(err, SAVE_FAILED));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal onClose={onClose}>
      <h2 className="text-base font-semibold">
        {set === null ? "New schedule set" : "Edit schedule set"}
      </h2>
      <form className="mt-3 space-y-3" onSubmit={onSubmit} noValidate>
        <label className="block">
          <span className="label-text text-xs uppercase text-base-content/60">
            Name
          </span>
          <input
            className="input input-bordered input-sm mt-1 w-full"
            aria-label="Name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={200}
          />
        </label>
        <div className="grid grid-cols-2 gap-2">
          <div>
            <span className="label-text text-xs uppercase text-base-content/60">
              Starts on
            </span>
            <DatePicker
              label="Starts on"
              value={`${startsOn}T00:00`}
              onChange={(value) => setStartsOn(value.slice(0, 10))}
            />
          </div>
          <div>
            <span className="label-text text-xs uppercase text-base-content/60">
              Ends on
            </span>
            <DatePicker
              label="Ends on"
              value={`${endsOn}T00:00`}
              onChange={(value) => setEndsOn(value.slice(0, 10))}
            />
          </div>
        </div>
        <div className="block">
          <span className="label-text text-xs uppercase text-base-content/60">
            Color
          </span>
          <div
            className="mt-1 flex flex-wrap gap-1"
            role="radiogroup"
            aria-label="Color token"
          >
            {PALETTE.map((cls, i) => (
              <button
                key={i}
                type="button"
                role="radio"
                aria-checked={colorToken === i}
                className={`h-6 w-10 rounded-md border-2 transition-shadow ${
                  colorToken === i
                    ? "shadow-lg shadow-base-content/20"
                    : "shadow-none"
                } ${cls}`}
                onClick={() => setColorToken(i)}
                aria-label={`Color ${i + 1}`}
              />
            ))}
          </div>
        </div>
        {errors.length > 0 && (
          <ul className="text-xs text-error" role="alert">
            {errors.map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        )}
        <div className="mt-4 flex justify-end gap-2">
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
      </form>
    </Modal>
  );
}
