import { AlertCircle, RefreshCw } from "lucide-react";
/** Renders a recoverable operation error. */
export function ErrorMessage({
  error,
  retry,
}: {
  error: Error | null | undefined;
  retry?: () => void;
}) {
  if (!error) return null;
  return (
    <div className="error-message" role="alert">
      <AlertCircle size={18} />
      <span>{error.message}</span>
      {retry && (
        <button className="text-button" onClick={retry}>
          <RefreshCw size={14} />
          重试
        </button>
      )}
    </div>
  );
}
/** Reserves the output surface while a request is loading. */
export function Loading() {
  return (
    <div className="skeleton-stack" aria-busy="true" aria-label="正在加载">
      <div className="skeleton" />
      <div className="skeleton" />
      <div className="skeleton" />
    </div>
  );
}
