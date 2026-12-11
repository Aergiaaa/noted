import { useEffect, useState } from "react";
import {
  api,
  isApiError,
  type ScheduleSet,
  type ScheduleSetsResponse,
} from "../lib/api";
import ScheduleSetRow from "../features/schedules/ScheduleSetRow";
import ScheduleSetForm from "../features/schedules/ScheduleSetForm";
import ErrorState from "../components/ui/ErrorState";
import EmptyState from "../components/ui/EmptyState";
import Toast, { type ToastData } from "../components/ui/Toast";

const LOAD_FAILED = "Couldn't load schedule sets.";
const DELETE_FAILED = "Couldn't delete the schedule set.";
const RESTORE_FAILED = "Couldn't restore the schedule set.";

export default function ScheduleSetsPage() {
  const [sets, setSets] = useState<ScheduleSet[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [form, setForm] = useState<
    { kind: "create" } | { kind: "edit"; set: ScheduleSet } | null
  >(null);
  const [toast, setToast] = useState<ToastData | null>(null);

  const load = async () => {
    setLoading(true);
    try {
      const res = await api<ScheduleSetsResponse>("/schedule-sets");
      setSets(res.data);
      setError(null);
    } catch (err: unknown) {
      setError(isApiError(err) ? err.message : LOAD_FAILED);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const deleteSet = async (id: string) => {
    try {
      await api(`/schedule-sets/${id}`, { method: "DELETE" });
      setToast({
        message: "Schedule set deleted",
        kind: "success",
        action: { label: "Undo", onAction: () => restoreSet(id) },
      });
      setSets((prev) => prev.filter((s) => s.id !== id));
    } catch (err: unknown) {
      setToast({
        message: isApiError(err) ? err.message : DELETE_FAILED,
        kind: "error",
      });
    }
  };

  const restoreSet = async (id: string) => {
    try {
      await api(`/schedule-sets/${id}/restore`, { method: "POST" });
      setToast(null);
      load();
    } catch (err: unknown) {
      setToast({
        message: isApiError(err) ? err.message : RESTORE_FAILED,
        kind: "error",
      });
    }
  };

  const dismissToast = () => setToast(null);

  if (error !== null) {
    return (
      <section>
        <h1 className="text-xl font-semibold">Schedule Sets</h1>
        <ErrorState message={error} onRetry={load} />
      </section>
    );
  }

  if (loading) {
    return (
      <section>
        <h1 className="text-xl font-semibold">Schedule Sets</h1>
        <div className="mt-4 space-y-3">
          {Array.from({ length: 3 }, (_, i) => (
            <div key={i} className="skeleton h-20" />
          ))}
        </div>
      </section>
    );
  }

  return (
    <section>
      <header className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-xl font-semibold">Schedule Sets</h1>
        <button
          type="button"
          className="btn btn-primary btn-sm"
          onClick={() => setForm({ kind: "create" })}
        >
          New schedule set
        </button>
      </header>

      <div className="mt-4">
        {sets.length === 0 ? (
          <EmptyState
            message="No schedule sets yet."
            action={{
              label: "Create your first set",
              onClick: () => setForm({ kind: "create" }),
            }}
          />
        ) : (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {sets.map((set) => (
              <ScheduleSetRow
                key={set.id}
                set={set}
                onOpen={(s) => setForm({ kind: "edit", set: s })}
                onDelete={deleteSet}
              />
            ))}
          </div>
        )}
      </div>

      {form?.kind === "create" && (
        <ScheduleSetForm
          set={null}
          onClose={() => setForm(null)}
          onSaved={load}
        />
      )}
      {form?.kind === "edit" && (
        <ScheduleSetForm
          set={form.set}
          onClose={() => setForm(null)}
          onSaved={load}
        />
      )}

      {toast !== null && <Toast toast={toast} onDismiss={dismissToast} />}
    </section>
  );
}
