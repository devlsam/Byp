import React, { useEffect, useState } from 'react';
import {
  AlertCircle,
  AlertTriangle,
  Check,
  ChevronRight,
  Download,
  GhostLaneIcon,
  Plus,
  PuzzlePiece,
  RefreshCw,
  Trash2,
  X,
} from '../../icons';
import { MonochromeSwitchVisual } from '../ui/Controls';
import { PluginRequestForm } from './plugins/PluginRequestForm';
import { sanitizeGhostLaneText, useGhostLanePlugin } from './plugins/useGhostLanePlugin';

interface PluginsTabProps {
  connected: boolean;
  mode: string;
  activeTunBackend: string;
  isActive: boolean;
  onSyncState: () => Promise<unknown>;
}

const SERVICE_BADGE_LABEL: Record<string, string> = {
  running: 'Running',
  stopped: 'Stopped',
  starting: 'Starting',
  stopping: 'Stopping',
  conflict: 'Conflict',
  missing: 'Not Installed',
  unknown: 'Unknown',
};

const STAGE_LABEL: Record<string, string> = {
  downloading: 'Downloading Package',
  verifying: 'Verifying Signatures',
  installing: 'Installing Driver',
  loading: 'Starting Kernel Service',
};

/**
 * List-driven Plugins & Kernel Drivers management tab.
 */
export const PluginsTab: React.FC<PluginsTabProps> = React.memo(
  ({ connected, mode, activeTunBackend, isActive, onSyncState }) => {
    const [isExpanded, setIsExpanded] = useState<boolean>(true);
    const [wideDetailsOpen, setWideDetailsOpen] = useState<boolean>(false);
    const [showRequestModal, setShowRequestModal] = useState<boolean>(false);

    useEffect(() => {
      if (!showRequestModal) return;
      const handleKeyDown = (e: KeyboardEvent) => {
        if (e.key === 'Escape') setShowRequestModal(false);
      };
      window.addEventListener('keydown', handleKeyDown);
      return () => window.removeEventListener('keydown', handleKeyDown);
    }, [showRequestModal]);

    const {
      status,
      busyAction,
      progress,
      actionError,
      refreshStatus,
      handleDownload,
      handleInstall,
      handleLoad,
      handleUnload,
      handleToggleEnabled,
      handleUninstall,
      handleDeleteFiles,
      handleRestartAsAdmin,
    } = useGhostLanePlugin({ connected, activeTunBackend, isActive, onSyncState });

    const isElevated = status?.isElevated ?? true;
    const isDownloaded = Boolean(status?.downloaded && status?.verified);
    const isInstalled = Boolean(status?.installed);
    const svcState = status?.serviceState || 'missing';
    const isRunning = svcState === 'running';
    const isBusy = busyAction !== null;
    const isTunMode = mode === 'tun' || mode === 'upstream';

    const stateLabel = isInstalled
      ? SERVICE_BADGE_LABEL[svcState] || svcState
      : isDownloaded
        ? 'Ready'
        : 'Not Downloaded';

    const rawError =
      actionError ||
      status?.conflictMessage ||
      (status && !status.connected && status.driverAvailable === -1 ? status.lastError : '');
    const visibleError = sanitizeGhostLaneText(rawError);

    const tunRouteText =
      connected && isTunMode
        ? activeTunBackend === 'ghost_lane'
          ? 'Ghost Lane'
          : 'Wintun'
        : status?.enabled
          ? 'Auto'
          : 'Off';

    const statusBadgeClass = status?.activeInTun
      ? 'bg-white text-black border-white font-semibold'
      : isRunning
        ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30'
        : svcState === 'conflict'
          ? 'bg-rose-500/15 text-rose-300 border-rose-500/30'
          : isInstalled || isDownloaded
            ? 'bg-white/5 text-zinc-300 border-white/15'
            : 'bg-white/[0.04] text-zinc-400 border-white/10';

    const renderProgressBox = () =>
      progress ? (
        <div className="p-2.5 rounded-xl bg-[#0e1015] border border-white/10 space-y-1.5">
          <div className="flex items-center justify-between gap-2 text-[10px]">
            <span className="font-medium text-white truncate">
              {STAGE_LABEL[progress.stage] || 'Working...'}
            </span>
            <span className="font-mono text-zinc-300 tabular-nums shrink-0">
              {progress.percent}%
            </span>
          </div>
          <div className="h-1.5 w-full rounded-full bg-white/10 overflow-hidden">
            <div
              className="h-full bg-white transition-all duration-200 shadow-[0_0_8px_rgba(255,255,255,0.7)]"
              style={{ width: `${Math.max(4, Math.min(100, progress.percent || 0))}%` }}
            />
          </div>
          {progress.message && (
            <div className="text-[9.5px] text-zinc-400 truncate">
              {sanitizeGhostLaneText(progress.message)}
            </div>
          )}
        </div>
      ) : null;

    const renderNotices = () => (
      <>
        {status?.needsRestart && (
          <div className="p-2.5 rounded-xl bg-amber-500/10 border border-amber-500/25 flex items-center gap-2 text-[10px] text-amber-200">
            <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
            <span>Restart Windows once to finish loading the signed driver.</span>
          </div>
        )}
        {visibleError && (
          <div className="p-2.5 rounded-xl bg-rose-500/10 border border-rose-500/25 flex items-start gap-2 text-[10px] text-rose-200 leading-snug">
            <AlertCircle className="w-3.5 h-3.5 text-rose-300 shrink-0 mt-0.5" />
            <span className="break-words">{visibleError}</span>
          </div>
        )}
      </>
    );

    const renderDetailStripAndSwitch = () => (
      <>
        <div className="grid grid-cols-3 gap-1.5 text-[10px]">
          <div className="px-2.5 py-2 rounded-xl bg-[#101217] border border-white/[0.06]">
            <div className="text-[9px] text-zinc-500">Package</div>
            <div className="font-mono text-zinc-200 mt-0.5 truncate flex items-center gap-1">
              {isDownloaded ? (
                <>
                  <Check className="w-2.5 h-2.5 text-emerald-400 shrink-0" />
                  <span>Verified</span>
                </>
              ) : (
                <span>Missing</span>
              )}
            </div>
          </div>
          <div className="px-2.5 py-2 rounded-xl bg-[#101217] border border-white/[0.06]">
            <div className="text-[9px] text-zinc-500">Driver</div>
            <div className="font-mono text-zinc-200 mt-0.5 truncate">
              {SERVICE_BADGE_LABEL[svcState] || svcState}
            </div>
          </div>
          <div className="px-2.5 py-2 rounded-xl bg-[#101217] border border-white/[0.06]">
            <div className="text-[9px] text-zinc-500">TUN Route</div>
            <div className="font-mono text-zinc-200 mt-0.5 truncate flex items-center gap-1">
              {connected && isTunMode && activeTunBackend === 'ghost_lane' && (
                <GhostLaneIcon className="w-3 h-3 text-white shrink-0" />
              )}
              <span>{tunRouteText}</span>
            </div>
          </div>
        </div>

        {isInstalled && (
          <button
            type="button"
            role="switch"
            aria-checked={Boolean(status?.enabled)}
            disabled={isBusy}
            onClick={handleToggleEnabled}
            className="w-full text-left flex items-center justify-between gap-3 px-3 py-2.5 rounded-xl bg-[#121318] border border-white/[0.07] hover:border-white/15 cursor-pointer disabled:opacity-50 transition-colors"
          >
            <div className="min-w-0 space-y-0.5">
              <div className="text-[11px] font-semibold text-white">
                Use Ghost Lane in TUN
              </div>
              <div className="text-[9.5px] text-zinc-400 leading-snug">
                Auto-wakes on Connect and unloads cleanly when BYP exits.
              </div>
            </div>
            <MonochromeSwitchVisual enabled={Boolean(status?.enabled)} />
          </button>
        )}
      </>
    );

    const renderPrimaryAction = (compactSize: boolean) => {
      const baseBtn = compactSize
        ? 'flex-1 min-w-[130px] py-2 px-3 rounded-xl text-[11px] font-semibold flex items-center justify-center gap-1.5 cursor-pointer disabled:opacity-40'
        : 'px-3.5 py-2 rounded-xl text-[11.5px] font-semibold flex items-center justify-center gap-1.5 cursor-pointer disabled:opacity-40 whitespace-nowrap';

      if (!isDownloaded && !isInstalled) {
        return (
          <button
            type="button"
            disabled={isBusy}
            onClick={handleDownload}
            className={`${baseBtn} bg-white hover:bg-zinc-200 text-black`}
          >
            <Download className="w-3.5 h-3.5" />
            <span>
              {busyAction === 'download'
                ? 'Setting up...'
                : isElevated
                  ? 'Download & Load'
                  : 'Download'}
            </span>
          </button>
        );
      }
      if (isDownloaded && !isInstalled) {
        return (
          <button
            type="button"
            disabled={isBusy || !isElevated}
            onClick={handleInstall}
            className={`${baseBtn} bg-white hover:bg-zinc-200 text-black`}
          >
            <GhostLaneIcon className="w-3.5 h-3.5" />
            <span>{busyAction === 'install' ? 'Installing...' : 'Install & Load'}</span>
          </button>
        );
      }
      if (isInstalled && !isRunning) {
        return (
          <button
            type="button"
            disabled={isBusy || !isElevated}
            onClick={handleLoad}
            className={`${baseBtn} bg-white hover:bg-zinc-200 text-black`}
          >
            <GhostLaneIcon className="w-3.5 h-3.5" />
            <span>{busyAction === 'load' ? 'Loading...' : 'Load Driver'}</span>
          </button>
        );
      }
      return (
        <button
          type="button"
          disabled={isBusy || !isElevated}
          onClick={handleUnload}
          className={`${baseBtn} bg-white/[0.08] hover:bg-white/[0.15] border border-white/15 text-white`}
        >
          <GhostLaneIcon className="w-3.5 h-3.5" />
          <span>{busyAction === 'unload' ? 'Unloading...' : 'Unload Driver'}</span>
        </button>
      );
    };

    const renderSecondaryDestructiveAction = () => {
      if (isDownloaded && !isInstalled) {
        return (
          <button
            type="button"
            disabled={isBusy}
            onClick={handleDeleteFiles}
            className="py-2 px-2.5 rounded-xl bg-white/[0.06] hover:bg-rose-500/20 border border-white/10 hover:border-rose-500/30 text-zinc-300 hover:text-rose-200 text-[11px] font-medium flex items-center gap-1.5 cursor-pointer disabled:opacity-40"
            title="Delete staged driver files"
          >
            <Trash2 className="w-3.5 h-3.5" />
            <span>Delete</span>
          </button>
        );
      }
      if (isInstalled) {
        return (
          <button
            type="button"
            disabled={isBusy || !isElevated}
            onClick={handleUninstall}
            className="py-2 px-2.5 rounded-xl bg-white/[0.06] hover:bg-rose-500/20 border border-white/10 hover:border-rose-500/30 text-zinc-300 hover:text-rose-200 text-[11px] font-medium flex items-center gap-1.5 cursor-pointer disabled:opacity-40"
          >
            <Trash2 className="w-3.5 h-3.5" />
            <span>{busyAction === 'uninstall' ? 'Removing...' : 'Uninstall'}</span>
          </button>
        );
      }
      return null;
    };

    return (
      <div className="flex-1 min-h-0 flex flex-col p-5 md:py-4 space-y-3.5 overflow-y-auto">
        {/* Header */}
        <div className="flex items-center justify-between gap-2 shrink-0">
          <div className="min-w-0">
            <h2 className="text-sm md:text-[15px] font-semibold text-white tracking-tight flex items-center gap-2">
              <PuzzlePiece className="w-4 h-4 text-zinc-200 shrink-0" />
              <span className="truncate">Plugins & Drivers</span>
            </h2>
            <p className="text-[11px] text-zinc-400 mt-0.5">
              Native extensions and kernel drivers managed by BYP.
            </p>
          </div>

          <button
            type="button"
            disabled={isBusy}
            onClick={() => void refreshStatus()}
            title="Refresh plugin status"
            className="p-1.5 md:px-3 md:py-1.5 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] border border-white/10 text-zinc-300 hover:text-white cursor-pointer disabled:opacity-40 shrink-0 flex items-center gap-1.5 text-[11px] font-medium"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${isBusy ? 'animate-spin' : ''}`} />
            <span className="hidden md:inline">Refresh</span>
          </button>
        </div>

        {/* Admin Elevation Banner */}
        {!isElevated && (
          <div className="p-3 rounded-2xl bg-amber-500/10 border border-amber-500/25 flex items-center justify-between gap-3 shrink-0">
            <div className="flex items-start gap-2.5 min-w-0">
              <AlertTriangle className="w-4 h-4 text-amber-300 shrink-0 mt-0.5" />
              <div className="text-[10.5px] text-amber-100/90 leading-snug">
                <div className="font-semibold text-amber-200">Administrator Required</div>
                Installing, loading, or removing kernel drivers requires Admin rights.
              </div>
            </div>
            <button
              type="button"
              onClick={handleRestartAsAdmin}
              className="px-2.5 py-1.5 rounded-xl bg-white hover:bg-zinc-200 text-black text-[10.5px] font-semibold shrink-0 cursor-pointer whitespace-nowrap"
            >
              Restart Admin
            </button>
          </div>
        )}

        {/* Section Header */}
        <div className="flex items-center justify-between px-1 shrink-0">
          <span className="text-[10px] font-semibold uppercase tracking-wider text-zinc-400">
            Available Plugins
          </span>
          <span className="text-[10px] font-mono text-zinc-500">1 plugin</span>
        </div>

        {/* LANDSCAPE HERO PLUGIN CARD (Mockup 2) */}
        <div className="hidden md:block shrink-0 space-y-3">
          <div
            className={`modern-surface rounded-2xl overflow-hidden border transition-colors ${
              status?.activeInTun
                ? 'border-white/35 shadow-[0_0_20px_rgba(255,255,255,0.06)]'
                : 'border-white/10'
            }`}
          >
            <div className="p-4 flex items-center justify-between gap-4">
              <div className="flex items-center gap-3.5 min-w-0 flex-1">
                <div className="w-11 h-11 rounded-xl bg-white/[0.06] border border-white/10 flex items-center justify-center shrink-0">
                  <GhostLaneIcon className="w-6 h-6 text-white" />
                </div>

                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 min-w-0">
                    <span className="text-sm font-semibold text-white truncate">Ghost Lane</span>
                    {status?.activeInTun && (
                      <span className="text-[8.5px] font-mono uppercase px-1.5 py-[1px] rounded bg-white text-black font-bold tracking-wider shrink-0">
                        ACTIVE
                      </span>
                    )}
                    <span
                      className={`text-[9px] font-mono px-2 py-0.5 rounded-full border whitespace-nowrap shrink-0 ${statusBadgeClass}`}
                    >
                      {progress ? `${progress.percent}%` : stateLabel}
                    </span>
                  </div>
                  <div className="text-[10.5px] font-mono text-zinc-400 mt-0.5 truncate">
                    Kernel driver · v{status?.version || '1.3.0.0'} · {status?.arch || 'amd64'}
                  </div>
                  <div className="text-[11px] text-zinc-400 mt-0.5 truncate">
                    Process-based IPv4 split routing with zero userspace proxy overhead.
                  </div>
                </div>
              </div>

              <div className="flex items-center gap-2 shrink-0">
                {renderPrimaryAction(false)}
                <button
                  type="button"
                  onClick={() => setWideDetailsOpen((prev) => !prev)}
                  title={wideDetailsOpen ? 'Hide driver details' : 'Show driver details & settings'}
                  className="p-2 rounded-xl bg-white/[0.05] hover:bg-white/[0.1] border border-white/10 text-zinc-400 hover:text-white cursor-pointer"
                >
                  <ChevronRight
                    className={`w-3.5 h-3.5 transition-transform duration-200 ${
                      wideDetailsOpen ? 'rotate-90 text-white' : ''
                    }`}
                  />
                </button>
              </div>
            </div>

            {(progress || status?.needsRestart || visibleError) && (
              <div className="px-4 pb-3 space-y-2">
                {renderProgressBox()}
                {renderNotices()}
              </div>
            )}

            {wideDetailsOpen && (
              <div className="p-4 pt-3 space-y-3 border-t border-white/[0.06] bg-black/25">
                {renderDetailStripAndSwitch()}
                <div className="flex items-center justify-between gap-2 pt-1 text-[10px] text-zinc-500">
                  <span>
                    Direct rules require full <code className="text-zinc-300">.exe</code> paths ·{' '}
                    <span className="font-mono">
                      {status?.dllSupported ? 'ABI OK' : 'ABI Missing'}
                    </span>
                  </span>
                  {renderSecondaryDestructiveAction()}
                </div>
              </div>
            )}
          </div>
        </div>

        {/* LANDSCAPE BOTTOM COMMUNITY REQUESTS BAR + MODAL */}
        <div className="hidden md:block mt-auto pt-3 border-t border-white/[0.08] shrink-0">
          <div className="modern-surface rounded-2xl px-4 py-3 border border-white/10 flex items-center justify-between gap-4">
            <div className="min-w-0">
              <div className="text-xs font-semibold text-white">Community Requests</div>
              <div className="text-[10.5px] text-zinc-400 mt-0.5 truncate">
                Suggest a new plugin or kernel integration on GitHub.
              </div>
            </div>
            <button
              type="button"
              onClick={() => setShowRequestModal(true)}
              className="px-3.5 py-2 rounded-xl bg-white/[0.08] hover:bg-white/[0.15] border border-white/15 text-white text-[11.5px] font-semibold flex items-center gap-1.5 cursor-pointer shrink-0 whitespace-nowrap"
            >
              <span>New Request</span>
              <Plus className="w-3 h-3" />
            </button>
          </div>
        </div>

        {/* COMPACT PLUGINS CARD & INLINE REQUEST FORM (unchanged < 768px) */}
        <div className="md:hidden space-y-3.5">
          <div
            className={`shrink-0 contain-row modern-surface rounded-2xl overflow-hidden border transition-colors ${
              status?.activeInTun
                ? 'border-white/35 shadow-[0_0_20px_rgba(255,255,255,0.06)]'
                : 'border-white/10'
            }`}
          >
            {/* List Row Summary */}
            <button
              type="button"
              onClick={() => setIsExpanded((prev) => !prev)}
              className="w-full text-left p-3 bg-white/[0.02] hover:bg-white/[0.05] flex items-center justify-between gap-2 cursor-pointer select-none"
            >
              <div className="flex items-center gap-2.5 min-w-0 flex-1">
                <div className="w-8 h-8 rounded-lg bg-white/[0.06] border border-white/10 flex items-center justify-center shrink-0 relative">
                  <GhostLaneIcon className="w-4 h-4 text-white" />
                  <div
                    className={`w-2 h-2 rounded-full absolute -bottom-0.5 -right-0.5 ring-2 ring-[#121318] ${
                      status?.activeInTun
                        ? 'bg-white shadow-[0_0_7px_rgba(255,255,255,0.9)]'
                        : isRunning
                          ? 'bg-zinc-200'
                          : isInstalled || isDownloaded
                            ? 'bg-zinc-500'
                            : 'bg-white/20'
                    }`}
                  />
                </div>

                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span className="text-xs font-semibold text-white truncate">Ghost Lane</span>
                    {status?.activeInTun && (
                      <span className="text-[8px] font-mono uppercase px-1.5 py-[1px] rounded bg-white text-black font-bold tracking-wider shrink-0">
                        ACTIVE
                      </span>
                    )}
                  </div>

                  <div className="flex items-center gap-1.5 mt-1 min-w-0">
                    <span className="text-[9px] font-mono uppercase px-1.5 py-[1px] rounded bg-white/10 text-zinc-200 font-semibold border border-white/10 shrink-0">
                      DRIVER
                    </span>
                    <span className="text-[9px] font-mono uppercase px-1.5 py-[1px] rounded bg-zinc-800/90 text-zinc-300 font-medium border border-white/10 shrink-0">
                      PLUGIN
                    </span>
                    <span className="text-[10px] font-mono text-zinc-500 truncate">
                      v{status?.version || '1.3.0.0'} · {status?.arch || 'amd64'}
                    </span>
                  </div>
                </div>
              </div>

              <div className="flex items-center gap-1.5 shrink-0">
                <span
                  className={`text-[9px] font-mono px-2 py-0.5 rounded-full border whitespace-nowrap ${statusBadgeClass}`}
                >
                  {progress ? `${progress.percent}%` : stateLabel}
                </span>
                <ChevronRight
                  className={`w-3.5 h-3.5 text-zinc-400 transition-transform duration-200 ${
                    isExpanded ? 'rotate-90 text-white' : ''
                  }`}
                />
              </div>
            </button>

            {/* Expanded Detail Drawer */}
            {isExpanded && (
              <div className="p-3 space-y-3 border-t border-white/5 bg-black/25">
                <p className="text-[10.5px] text-zinc-400 leading-relaxed">
                  Kernel-level IPv4 split-tunneling driver for direct app exclusions with zero userspace proxy overhead.
                </p>

                {renderProgressBox()}
                {renderDetailStripAndSwitch()}
                {renderNotices()}

                {/* Lifecycle Controls */}
                <div className="flex flex-wrap items-center gap-2">
                  {renderPrimaryAction(true)}
                  {renderSecondaryDestructiveAction()}
                </div>

                {/* Technical Footer Note */}
                <div className="pt-2 border-t border-white/[0.05] text-[9.5px] text-zinc-500 flex items-center justify-between gap-2">
                  <span className="truncate">
                    Direct rules require full <code className="text-zinc-300">.exe</code> paths
                  </span>
                  <span className="font-mono shrink-0">
                    {status?.dllSupported ? 'ABI OK' : 'ABI Missing'}
                  </span>
                </div>
              </div>
            )}
          </div>

          <div className="flex items-center justify-between px-1 pt-1 shrink-0">
            <span className="text-[10px] font-semibold uppercase tracking-wider text-zinc-400">
              Community Requests
            </span>
            <span className="text-[10px] font-mono text-zinc-500">GitHub</span>
          </div>

          <PluginRequestForm />
        </div>

        {/* Modal for Community Requests in Landscape Mode */}
        {showRequestModal && (
          <div
            onClick={() => setShowRequestModal(false)}
            className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4"
          >
            <div
              onClick={(e) => e.stopPropagation()}
              className="w-full max-w-[440px] rounded-3xl bg-[#14161c] border border-white/15 shadow-2xl overflow-hidden"
            >
              <div className="px-4 py-3 border-b border-white/10 flex items-center justify-between">
                <span className="text-xs font-semibold text-white">Community Plugin Request</span>
                <button
                  type="button"
                  onClick={() => setShowRequestModal(false)}
                  aria-label="Close modal"
                  className="p-1 rounded-lg text-zinc-400 hover:text-white hover:bg-white/10 cursor-pointer"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              </div>
              <div className="p-4">
                <PluginRequestForm />
              </div>
            </div>
          </div>
        )}
      </div>
    );
  }
);

PluginsTab.displayName = 'PluginsTab';
