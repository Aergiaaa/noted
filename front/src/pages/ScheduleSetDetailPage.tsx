import { useEffect, useState } from "react";
import { useParams } from "react-router";
import { api, isApiError, type ScheduleSetDetailResponse } from "../lib/api";
import ScheduleSetDetail from "../features/schedules/ScheduleSetDetail";
import ErrorState from "../components/ui/ErrorState";
import WeekPreview from "../features/schedules/WeekPreview";

const LOAD_FAILED = "Couldn't load the schedule set.";

export default function ScheduleSetDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [detail, setDetail] = useState<ScheduleSetDetailResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  // Retry and post-save reloads re-run the effect; the id alone never changes.
  const [nonce, setNonce] = useState(0);

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    setLoading(true);
    setError(null);
    api<ScheduleSetDetailResponse>(`/schedule-sets/${id}`)
      .then((res) => {
        if (!cancelled) {
          setDetail(res);
          setError(null);
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(isApiError(err) ? err.message : LOAD_FAILED);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [id, nonce]);

  const refresh = () => setNonce((n) => n + 1);

  if (error !== null) {
    return (
      <section>
        <ErrorState message={error} onRetry={refresh} />
      </section>
    );
  }

  if (loading || !detail) {
    return (
      <section>
        <div className="flex min-h-screen items-center justify-center">
          <span
            className="loading loading-spinner loading-lg"
            role="status"
            aria-label="Loading"
          />
        </div>
      </section>
    );
  }

  return (
    <section>
      <ScheduleSetDetail
        set={detail}
        events={detail.events}
        onSaved={refresh}
      />
      {detail.events.length > 0 && (
        <div className="mt-6">
          <h3 className="text-base font-semibold mb-3">Week preview</h3>
          <WeekPreview events={detail.events} selectedDate={new Date()} />
        </div>
      )}
    </section>
  );
}
