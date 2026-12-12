import React from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import { ArrowDown, RefreshCw, Sparkles } from '../../../icons';
import { PrecisionTrackControl, SwitchRow } from '../../ui/Controls';
import type { UpdateStatusState } from '../../../hooks/useAppUpdater';

const UPDATE_INTERVAL_PRESETS = [
  { value: 1, label: '1h' },
  { value: 4, label: '4h', hint: 'Std' },
  { value: 12, label: '12h' },
  { value: 24, label: '24h' },
];

export interface UpdatesSettingsCardProps {
  appVersion: string;
  autoCheckEnabled: boolean;
  autoCheckHours: number;
  isChecking: boolean;
  isUpdating: boolean;
  downloadProgress: number;
  updateStatus: UpdateStatusState;
  skippedVersion: string | null;
  onToggleAutoCheckUpdates: () => void;
  onChangeAutoCheckHours: (hours: number) => void;
  onCheckUpdates: () => void;
  onDownloadUpdate: () => void;
  onRestartApp: () => void;
  onResetSkippedVersion: () => void;
}

/**
 * Software updates status, periodic interval selector, and manual update actions card.
 */
export const UpdatesSettingsCard: React.FC<UpdatesSettingsCardProps> = React.memo(
  ({
    appVersion,
    autoCheckEnabled,
    autoCheckHours,
    isChecking,
    isUpdating,
    downloadProgress,
    updateStatus,
    skippedVersion,
    onToggleAutoCheckUpdates,
    onChangeAutoCheckHours,
    onCheckUpdates,
    onDownloadUpdate,
    onRestartApp,
    onResetSkippedVersion,
  }) => {
    return (
      <div className="modern-surface rounded-2xl p-4 space-y-3 border border-white/10">
        <div className="flex items-center justify-between">
          <div className="flex items-center space-x-2">
            <Sparkles className="w-4 h-4 text-white" />
            <span className="text-xs font-semibold text-zinc-200">Software Updates</span>
          </div>
          <span className="text-[10px] font-mono font-semibold px-2 py-0.5 rounded-full bg-white/10 text-zinc-300">
            v{appVersion}
          </span>
        </div>

        <p className="text-[11px] text-zinc-400">
          Checks GitHub Releases for new desktop client versions and triggers update alerts.
        </p>

        <div className="rounded-xl bg-[#121317] border border-white/[0.06] divide-y divide-white/[0.06] overflow-hidden">
          <SwitchRow
            variant="embedded"
            title="Periodic Auto-Check"
            badge={autoCheckEnabled ? `Every ${autoCheckHours}h` : 'Off'}
            description="Background update checks while running. Startup alerts & manual checks stay active."
            enabled={autoCheckEnabled}
            onToggle={onToggleAutoCheckUpdates}
          />

          <AnimatePresence initial={false}>
            {autoCheckEnabled && (
              <motion.div
                initial={{ opacity: 0, height: 0 }}
                animate={{ opacity: 1, height: 'auto' }}
                exit={{ opacity: 0, height: 0 }}
                transition={{ duration: 0.16, ease: 'easeOut' }}
                className="overflow-hidden"
              >
                <div className="p-2.5 bg-[#0b0c10]">
                  <PrecisionTrackControl
                    embedded
                    label="Check Interval"
                    ariaLabel="Auto update check interval in hours"
                    value={autoCheckHours}
                    min={1}
                    max={24}
                    presets={UPDATE_INTERVAL_PRESETS}
                    headerRight={
                      <span className="text-[9px] font-mono text-zinc-400">hours (1–24h)</span>
                    }
                    onCommit={onChangeAutoCheckHours}
                  />
                </div>
              </motion.div>
            )}
          </AnimatePresence>
        </div>

        {skippedVersion && (
          <div className="flex items-center justify-between p-2.5 rounded-xl bg-white/[0.04] border border-white/10 text-[11px]">
            <span className="text-zinc-300">
              Notification suppressed for{' '}
              <span className="font-mono text-white font-semibold">{skippedVersion}</span>
            </span>
            <button
              type="button"
              onClick={onResetSkippedVersion}
              className="text-zinc-300 hover:text-white text-[10px] font-semibold underline underline-offset-2 cursor-pointer"
            >
              Reset
            </button>
          </div>
        )}

        {updateStatus && (
          <div
            className={`p-2.5 rounded-xl text-xs font-medium border ${
              updateStatus.type === 'available'
                ? 'bg-white/10 border-white/20 text-white'
                : updateStatus.type === 'downloading'
                  ? 'bg-sky-500/10 border-sky-500/30 text-sky-300'
                  : updateStatus.type === 'ready'
                    ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-300'
                    : updateStatus.type === 'latest'
                      ? 'bg-emerald-500/10 border-emerald-500/20 text-emerald-400'
                      : 'bg-rose-500/10 border-rose-500/30 text-rose-300'
            }`}
          >
            <div className="flex items-center justify-between">
              <span>{updateStatus.message}</span>
              {updateStatus.version && (
                <span className="font-mono text-[10px] bg-white/10 px-1.5 py-0.5 rounded">
                  {updateStatus.version}
                </span>
              )}
            </div>
            {updateStatus.type === 'downloading' && (
              <div className="mt-2 w-full bg-white/10 rounded-full h-1.5 overflow-hidden">
                <div
                  className="bg-white h-full transition-[width] duration-150 shadow-[0_0_8px_rgba(255,255,255,0.7)]"
                  style={{ width: `${downloadProgress}%` }}
                />
              </div>
            )}
          </div>
        )}

        <div className="flex items-center justify-end space-x-2 pt-1">
          {updateStatus?.type === 'ready' ? (
            <button
              type="button"
              onClick={onRestartApp}
              className="px-3.5 py-1.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 text-black text-xs font-semibold will-change-transform transition-transform duration-150 active:scale-95 shadow-md flex items-center space-x-1.5 cursor-pointer"
            >
              <RefreshCw className="w-3 h-3 text-black" />
              <span>Restart & Apply Update</span>
            </button>
          ) : updateStatus?.type === 'available' ? (
            <button
              type="button"
              disabled={isUpdating}
              onClick={onDownloadUpdate}
              className="px-3.5 py-1.5 rounded-xl bg-white hover:bg-zinc-200 text-black text-xs font-semibold will-change-transform transition-transform duration-150 active:scale-95 shadow-md flex items-center space-x-1.5 cursor-pointer disabled:opacity-50"
            >
              <ArrowDown className="w-3 h-3 text-black" />
              <span>{isUpdating ? 'Downloading...' : 'Download & Install'}</span>
            </button>
          ) : (
            <button
              type="button"
              disabled={isChecking}
              onClick={onCheckUpdates}
              className="px-3.5 py-1.5 rounded-xl bg-white/[0.08] hover:bg-white/[0.14] border border-white/10 text-white text-xs font-medium will-change-transform transition-transform duration-150 active:scale-95 shadow-sm flex items-center space-x-1.5 cursor-pointer disabled:opacity-50"
            >
              <RefreshCw className={`w-3 h-3 text-zinc-300 ${isChecking ? 'animate-spin' : ''}`} />
              <span>{isChecking ? 'Checking...' : 'Check for Updates'}</span>
            </button>
          )}
        </div>
      </div>
    );
  }
);

UpdatesSettingsCard.displayName = 'UpdatesSettingsCard';

