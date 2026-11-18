import { AlertTriangle, RotateCw } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { isChunkLoadError, reloadOnceForStaleChunk } from '@/shared/utils/chunkReload';
import { Button } from './Button';

interface ErrorBoundaryProps {
  children: React.ReactNode;
}

interface ErrorBoundaryState {
  hasError: boolean;
  staleChunk: boolean;
}

// A stale chunk stays rejected, so retrying in place cannot work: reload instead.
const ErrorFallback: React.FC<{ onRetry: () => void; staleChunk: boolean }> = ({ onRetry, staleChunk }) => {
  const { t } = useTranslation('common');

  return (
    <div
      role="alert"
      className="border-border bg-surface flex flex-col items-center gap-3 rounded-lg border px-5 py-11 text-center"
    >
      <div className="bg-error/15 text-error flex size-11 items-center justify-center rounded-lg">
        <AlertTriangle className="h-5 w-5" />
      </div>
      <p className="text-text-primary text-lg font-bold">{t('errorBoundary.title')}</p>
      <p className="text-text-secondary max-w-md text-sm">{t('errorBoundary.description')}</p>
      <div className="mt-1 flex flex-wrap justify-center gap-2">
        <Button variant="primary" icon={<RotateCw className="h-4 w-4" />} onClick={staleChunk ? () => window.location.reload() : onRetry}>
          {staleChunk ? t('errorBoundary.reload') : t('errorState.retry')}
        </Button>
        <Link
          to="/dashboard"
          className="border-border bg-surface-elevated text-text-primary hover:bg-surface-hover focus-visible:ring-primary flex items-center justify-center gap-2 rounded-md border px-3 py-2 text-sm font-medium transition-all focus-visible:ring-2 focus-visible:outline-none"
        >
          {t('errorBoundary.backToDashboard')}
        </Link>
      </div>
    </div>
  );
};

/**
 * Catches a render throw and swaps the subtree for a fallback instead of
 * unmounting the whole React tree. The thrown error and its component stack go
 * to the console only — the fallback never renders them.
 *
 * Give it a `key` tied to the route (e.g. `location.pathname`) so navigating
 * remounts the boundary and clears a caught error.
 */
export class ErrorBoundary extends React.Component<ErrorBoundaryProps, ErrorBoundaryState> {
  state: ErrorBoundaryState = { hasError: false, staleChunk: false };

  static getDerivedStateFromError(error: unknown): ErrorBoundaryState {
    return { hasError: true, staleChunk: isChunkLoadError(error) };
  }

  componentDidCatch(error: Error, info: React.ErrorInfo) {
    console.error('[ErrorBoundary]', error, info.componentStack);
    if (isChunkLoadError(error)) reloadOnceForStaleChunk();
  }

  private reset = () => this.setState({ hasError: false, staleChunk: false });

  render() {
    if (this.state.hasError) return <ErrorFallback onRetry={this.reset} staleChunk={this.state.staleChunk} />;
    return this.props.children;
  }
}
