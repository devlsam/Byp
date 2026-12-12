import React from 'react';
import { AppService } from '../../bindings/changeme';
import { AlertTriangle, RefreshCw } from '../icons';

interface ErrorBoundaryState {
  hasError: boolean;
}

/**
 * Top-level React error boundary that displays a clean monochrome recovery screen
 * and forwards anonymized error signatures to the Go-side privacy scrubber & SHA-256 hasher.
 */
export class ErrorBoundary extends React.Component<
  { children: React.ReactNode },
  ErrorBoundaryState
> {
  state: ErrorBoundaryState = { hasError: false };

  static getDerivedStateFromError(): ErrorBoundaryState {
    return { hasError: true };
  }

  componentDidCatch(error: Error) {
    try {
      void AppService.ReportFrontendError({
        source: 'react_boundary',
        name: error?.name || 'Error',
        message: error?.message || 'render_error',
        component: 'app',
      }).catch(() => {});
    } catch {
      // Non-fatal: never block error fallback rendering.
    }
  }

  private handleReload = () => {
    window.location.reload();
  };

  render() {
    if (this.state.hasError) {
      return (
        <div className="min-h-screen w-full bg-[#09090b] text-white flex flex-col items-center justify-center p-6 select-none">
          <div className="modern-surface rounded-2xl border border-white/10 p-6 max-w-sm w-full text-center space-y-4">
            <div className="w-11 h-11 rounded-2xl bg-white/10 border border-white/15 flex items-center justify-center mx-auto">
              <AlertTriangle className="w-5 h-5 text-white" />
            </div>
            <div className="space-y-1.5">
              <h2 className="text-sm font-semibold text-white">Interface Recovered</h2>
              <p className="text-[11px] text-zinc-400 leading-relaxed">
                An unexpected UI error occurred. Your profiles, settings, and tunnel configuration are safe.
              </p>
            </div>
            <button
              type="button"
              onClick={this.handleReload}
              className="w-full py-2 px-3 rounded-xl bg-white hover:bg-zinc-200 text-black text-xs font-semibold flex items-center justify-center gap-1.5 cursor-pointer"
            >
              <RefreshCw className="w-3.5 h-3.5 text-black" />
              <span>Reload Interface</span>
            </button>
          </div>
        </div>
      );
    }

    return this.props.children;
  }
}

