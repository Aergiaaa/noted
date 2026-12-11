import type { ScheduleSet } from "../../lib/api";
import { formatDate } from "../../lib/format";

const PALETTE = [
  "bg-primary",
  "bg-secondary",
  "bg-accent",
  "bg-info",
  "bg-success",
  "bg-warning",
] as const;

interface ScheduleSetRowProps {
  set: ScheduleSet;
  onOpen: (set: ScheduleSet) => void;
  onDelete: (id: string) => void;
}

export default function ScheduleSetRow({
  set,
  onOpen,
  onDelete,
}: ScheduleSetRowProps) {
  const colorClass = PALETTE[set.color_token] ?? PALETTE[0];

  return (
    <div className="card bg-base-200 border border-base-300 flex flex-col">
      <div className="card-body p-3">
        <div className="flex items-start justify-between gap-2">
          <div className="flex items-center gap-2 min-w-0">
            <span
              data-testid="color-dot"
              className={`inline-block h-3 w-3 shrink-0 rounded ${colorClass}`}
              aria-hidden="true"
            />
            <h3 className="text-base font-semibold truncate">{set.name}</h3>
          </div>
        </div>
        <p className="mt-1 text-sm text-base-content/60">
          {formatDate(new Date(set.starts_on))} –{" "}
          {formatDate(new Date(set.ends_on))}
        </p>
      </div>
      <div className="card-actions p-2 border-t border-base-300 flex justify-end gap-1">
        <button
          type="button"
          className="btn btn-ghost btn-xs"
          onClick={() => onOpen(set)}
        >
          Open
        </button>
        <button
          type="button"
          className="btn btn-ghost btn-xs btn-error"
          onClick={() => onDelete(set.id)}
        >
          Delete
        </button>
      </div>
    </div>
  );
}
