import { useState } from "react";
import { useApi } from "../live";
import type { ApiError, NeedsMeRow } from "../api/types";
import { Button } from "../controls/Button";
import { Refusal } from "../options/Refusal";

// ManagedFactoryFailedFix is a Managed Factory failed item: why the service
// gave up on it, where, and the Start that tries again once the human has
// fixed the cause.
export function ManagedFactoryFailedFix({ row }: { row: NeedsMeRow }) {
  const api = useApi();
  const failed = row.managed_factory_failed!;
  const [error, setError] = useState<ApiError>();
  const start = () => {
    setError(undefined);
    api.startManagedFactory(row.project).then(undefined, (e: ApiError) => setError(e));
  };
  return (
    <section aria-label="Managed Factory failed" className="panel">
      <p>
        The service on <code>{failed.host}</code> stopped the Managed Factory: {failed.reason}
      </p>
      <p>Fix that, then start it again. It stays stopped until you do.</p>
      {error && <Refusal id="managed-factory-start-error" error={error} />}
      <Button type="button" variant="primary" onClick={start}>
        Start
      </Button>
    </section>
  );
}
