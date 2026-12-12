import React, { useCallback, useEffect, useState } from 'react';
import {
  ChevronRight,
  Github,
  Settings as SettingsIcon,
  Terminal,
  Trash2,
  Zap,
} from '../../icons';
import { AppService } from '../../../bindings/changeme';
import type { Settings } from '../../../bindings/changeme/internal/storage/models';
import type { TelemetryStatus } from '../../../bindings/changeme/internal/telemetry/models';
import { toast } from '../ui/Toaster';
import { confirmDialog } from '../ui/ConfirmModal';
import { SwitchRow } from '../ui/Controls';
import { openExternalUrl } from '../../utils/platform';
import type { UpdateStatusState } from '../../hooks/useAppUpdater';
import { DnsSettingsCard } from './settings/DnsSettingsCard';
import { UpdatesSettingsCard } from './settings/UpdatesSettingsCard';

interface SettingsTabProps {
  settings: Settings;
  onUpdateSettings: (
    patch: Partial<Settings>,
    opts?: { errorTitle?: string; silentError?: boolean }
  ) => Promise<boolean>;
  onSyncState?: () => Promise<unknown>;
  updater: {
    appVersion: string;
    isChecking: boolean;
    isUpdating: boolean;
    downloadProgress: number;
    updateStatus: UpdateStatusState;
    skippedVersion: string | null;
    checkForUpdates: () => void;
    downloadUpdate: () => void;
    restartApp: () => void;
    resetSkippedVersion: () => void;
  };
}

/**
 * Application preferences, auto-start, auto-connect, DNS resolvers, and update settings tab.
 */
export const SettingsTab: React.FC<SettingsTabProps> = React.memo(
  ({ settings, onUpdateSettings, onSyncState, updater }) => {
    const autoCheckEnabled = settings.autoCheckUpdates ?? true;
    const autoCheckHours =
      settings.autoCheckUpdateHours >= 1 && settings.autoCheckUpdateHours <= 24
        ? settings.autoCheckUpdateHours
        : 4;

    const [telemetryStatus, setTelemetryStatus] = useState<TelemetryStatus | null>(null);
    const [isTogglingAnalytics, setIsTogglingAnalytics] = useState<boolean>(false);
    const [isDeletingAnalytics, setIsDeletingAnalytics] = useState<boolean>(false);

    const loadTelemetryStatus = useCallback(async () => {
      try {
        const status = await AppService.GetTelemetryStatus();
        setTelemetryStatus(status);
      } catch {
        // Non-fatal: keep defaults
      }
    }, []);

    useEffect(() => {
      void loadTelemetryStatus();
    }, [settings.analyticsEnabled, loadTelemetryStatus]);

    const analyticsEnabled = telemetryStatus
      ? telemetryStatus.analyticsEnabled
      : Boolean(settings.analyticsEnabled);

    const handleToggleAutoStart = useCallback(async () => {
      const nextVal = !(settings.autoStart ?? true);
      const ok = await onUpdateSettings(
        { autoStart: nextVal },
        { errorTitle: 'Failed to change startup setting' }
      );
      if (ok) {
        toast.success(
          nextVal ? 'Start with Windows Enabled' : 'Start with Windows Disabled',
          nextVal
            ? 'The client will now launch automatically when Windows boots.'
            : 'Auto-launch on Windows startup has been disabled.'
        );
      }
    }, [onUpdateSettings, settings.autoStart]);

    const handleToggleAutoConnect = useCallback(async () => {
      const nextVal = !settings.autoConnect;
      const ok = await onUpdateSettings(
        { autoConnect: nextVal },
        { errorTitle: 'Failed to update auto-connect' }
      );
      if (ok) {
        toast.info(
          nextVal ? 'Auto-Connect Enabled' : 'Auto-Connect Disabled',
          nextVal ? 'Will connect automatically upon app launch.' : 'Will require manual connection.'
        );
      }
    }, [onUpdateSettings, settings.autoConnect]);

    const handleToggleAutoCheckUpdates = useCallback(async () => {
      const current = settings.autoCheckUpdates ?? true;
      const nextVal = !current;
      const ok = await onUpdateSettings({
        autoCheckUpdates: nextVal,
        autoCheckUpdatesConfigured: true,
      });
      if (ok) {
        toast.info(
          nextVal ? 'Periodic Update Check Enabled' : 'Periodic Update Check Disabled',
          nextVal
            ? `Will check GitHub Releases every ${autoCheckHours} hour${autoCheckHours > 1 ? 's' : ''} while running.`
            : 'Background interval checks disabled. Startup alerts & manual updates remain active.'
        );
      }
    }, [autoCheckHours, onUpdateSettings, settings.autoCheckUpdates]);

    const handleChangeAutoCheckHours = useCallback(
      async (hours: number) => {
        const clamped = Math.min(24, Math.max(1, Math.round(hours)));
        const ok = await onUpdateSettings({
          autoCheckUpdateHours: clamped,
          autoCheckUpdatesConfigured: true,
        });
        if (ok) {
          toast.info(
            'Update Check Interval Saved',
            `Auto-check scheduled every ${clamped} hour${clamped > 1 ? 's' : ''}.`
          );
        }
      },
      [onUpdateSettings]
    );

    const handleToggleAnalytics = async () => {
      if (isTogglingAnalytics) return;
      const next = !analyticsEnabled;
      setIsTogglingAnalytics(true);
      try {
        const updated = await AppService.SetAnalyticsEnabled(next);
        setTelemetryStatus(updated);
        await onSyncState?.();
        toast.success(next ? 'Anonymous analytics enabled' : 'Anonymous analytics disabled');
      } catch (err: any) {
        toast.error(err?.message || 'Failed to update analytics preference');
      } finally {
        setIsTogglingAnalytics(false);
      }
    };

    const handleDeleteAnalyticsData = async () => {
      if (isDeletingAnalytics) return;
      const confirmed = await confirmDialog.ask({
        title: 'Delete Analytics Data',
        message:
          'This clears queued analytics and diagnostic events, resets your anonymous analytics ID, and requests deletion of uploaded events from the telemetry server.',
        confirmText: 'Delete Analytics',
        cancelText: 'Cancel',
        isDestructive: true,
        icon: 'trash',
      });
      if (!confirmed) return;

      setIsDeletingAnalytics(true);
      try {
        const updated = await AppService.DeleteAnalyticsData();
        setTelemetryStatus(updated);
        await onSyncState?.();
        toast.success('Analytics data deleted and local analytics ID reset');
      } catch (err: any) {
        toast.error(
          err?.message || 'Could not complete remote analytics deletion; local data was cleared'
        );
        await loadTelemetryStatus();
      } finally {
        setIsDeletingAnalytics(false);
      }
    };

    const hasAnalyticsState =
      Boolean(telemetryStatus?.hasAnalyticsId) || (telemetryStatus?.pendingEvents ?? 0) > 0;

    return (
      <div className="flex-1 flex flex-col p-5 md:py-4 space-y-4 md:space-y-3.5 overflow-y-auto">
        <div className="flex flex-col space-y-1 shrink-0">
          <h2 className="text-sm md:text-[15px] font-semibold text-white tracking-tight flex items-center space-x-2">
            <SettingsIcon className="w-4 h-4 text-zinc-300" />
            <span>Application Settings</span>
          </h2>
          <p className="text-[11px] text-zinc-400 font-normal">
            General client preferences, system behavior, and runtime options.
          </p>
        </div>

        {/* LANDSCAPE GENERAL BEHAVIOR LIST CARD (Mockup 3) */}
        <div className="hidden md:block modern-surface rounded-2xl border border-white/10 overflow-hidden shrink-0">
          <div className="px-4 pt-3.5 pb-2 flex items-center justify-between border-b border-white/[0.06]">
            <span className="text-xs font-semibold text-zinc-200">General Behavior</span>
            <span className="text-[10px] text-zinc-500">System & Lifecycle</span>
          </div>

          <div className="divide-y divide-white/[0.06]">
            <SwitchRow
              variant="embedded"
              title="Start with Windows"
              badge="Default: ON"
              description="Launch client automatically on system boot (Starts minimized to Tray)"
              enabled={settings.autoStart ?? true}
              onToggle={() => void handleToggleAutoStart()}
            />

            <SwitchRow
              variant="embedded"
              title="Auto-Connect on Launch"
              description="Automatically initiate connection to active profile when client opens"
              enabled={Boolean(settings.autoConnect)}
              onToggle={() => void handleToggleAutoConnect()}
            />

            <div>
              <SwitchRow
                variant="embedded"
                title="Share Anonymous Diagnostics"
                badge="Opt-In"
                description="Send anonymous usage & SHA-256 hashed error stats (zero personal data)"
                enabled={analyticsEnabled}
                disabled={isTogglingAnalytics}
                onToggle={() => void handleToggleAnalytics()}
              />
              {hasAnalyticsState && (
                <div className="px-4 py-1.5 border-t border-white/[0.05] flex items-center justify-between gap-2 bg-black/20">
                  <span className="text-[9.5px] font-mono text-zinc-500">
                    {telemetryStatus?.pendingEvents
                      ? `${telemetryStatus.pendingEvents} queued`
                      : `Sessions: ${telemetryStatus?.sessionCount ?? 0}`}
                  </span>
                  <button
                    type="button"
                    onClick={() => void handleDeleteAnalyticsData()}
                    disabled={isDeletingAnalytics}
                    className="text-[9.5px] font-medium text-zinc-400 hover:text-rose-300 flex items-center gap-1 cursor-pointer disabled:opacity-50 transition-colors"
                  >
                    <Trash2 className="w-2.5 h-2.5" />
                    <span>{isDeletingAnalytics ? 'Deleting...' : 'Clear Data'}</span>
                  </button>
                </div>
              )}
            </div>
          </div>
        </div>

        {/* COMPACT GENERAL PREFERENCES CARD (unchanged < 768px) */}
        <div className="md:hidden modern-surface rounded-2xl p-4 space-y-3 border border-white/10">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-zinc-200">General Behavior</span>
            <span className="text-[10px] text-zinc-500">System & Lifecycle</span>
          </div>

          <div className="space-y-2">
            <SwitchRow
              title="Start with Windows"
              badge="Default: ON"
              description="Launch client automatically on system boot (Starts minimized to Tray)"
              enabled={settings.autoStart ?? true}
              onToggle={() => void handleToggleAutoStart()}
            />

            <SwitchRow
              title="Auto-Connect on Launch"
              description="Automatically initiate connection to active profile when client opens"
              enabled={Boolean(settings.autoConnect)}
              onToggle={() => void handleToggleAutoConnect()}
            />

            <div className="rounded-xl bg-[#121317] border border-white/5 overflow-hidden">
              <SwitchRow
                variant="embedded"
                title="Share Anonymous Diagnostics"
                badge="Opt-In"
                description="Send anonymous usage & SHA-256 hashed error stats (zero personal data)"
                enabled={analyticsEnabled}
                disabled={isTogglingAnalytics}
                onToggle={() => void handleToggleAnalytics()}
              />
              {hasAnalyticsState && (
                <div className="px-3 py-1.5 border-t border-white/5 flex items-center justify-between gap-2 bg-black/20">
                  <span className="text-[9.5px] font-mono text-zinc-500">
                    {telemetryStatus?.pendingEvents
                      ? `${telemetryStatus.pendingEvents} queued`
                      : `Sessions: ${telemetryStatus?.sessionCount ?? 0}`}
                  </span>
                  <button
                    type="button"
                    onClick={() => void handleDeleteAnalyticsData()}
                    disabled={isDeletingAnalytics}
                    className="text-[9.5px] font-medium text-zinc-400 hover:text-rose-300 flex items-center gap-1 cursor-pointer disabled:opacity-50 transition-colors"
                  >
                    <Trash2 className="w-2.5 h-2.5" />
                    <span>{isDeletingAnalytics ? 'Deleting...' : 'Clear Data'}</span>
                  </button>
                </div>
              )}
            </div>

            <div className="flex items-center justify-between p-3 rounded-xl bg-[#121317] border border-white/10">
              <div className="space-y-0.5 pr-3">
                <div className="flex items-center space-x-1.5">
                  <Terminal className="w-3.5 h-3.5 text-zinc-300" />
                  <span className="text-[11px] font-semibold text-white">Developer Logs</span>
                </div>
                <div className="text-[10px] text-zinc-400">
                  Open a dedicated real-time terminal window for live core & TUN logs
                </div>
              </div>
              <button
                type="button"
                onClick={() => void AppService.OpenDeveloperLogsWindow()}
                className="px-3 py-1.5 rounded-xl bg-white/10 hover:bg-white/20 text-white border border-white/15 text-xs font-medium shrink-0 flex items-center space-x-1.5 cursor-pointer transition-colors"
              >
                <Terminal className="w-3 h-3" />
                <span>Open Logs</span>
              </button>
            </div>

            <div className="flex items-center justify-between p-3 rounded-xl bg-[#121317] border border-white/10">
              <div className="space-y-0.5 pr-3">
                <div className="flex items-center space-x-1.5">
                  <Zap className="w-3.5 h-3.5 text-zinc-300" />
                  <span className="text-[11px] font-semibold text-white">
                    Performance Mode (Hide & Flush RAM)
                  </span>
                </div>
                <div className="text-[10px] text-zinc-400">
                  Frees WebView2 & Go memory pages and minimizes the application to System Tray
                </div>
              </div>
              <button
                type="button"
                onClick={() => AppService.HideWindow()}
                className="px-3 py-1.5 rounded-xl bg-white/10 hover:bg-white/20 text-white border border-white/15 text-xs font-medium shrink-0 flex items-center space-x-1 cursor-pointer"
              >
                <span>Enter Mode</span>
              </button>
            </div>
          </div>
        </div>

        {/* DNS & Anti-Sanction Configuration (2x3 Compact, 3x2 Landscape) */}
        <DnsSettingsCard settings={settings} onUpdateSettings={onUpdateSettings} />

        {/* LANDSCAPE DEVELOPER TOOLS & ACTIONS BAR (Mockup 3) */}
        <div className="hidden md:block modern-surface rounded-2xl border border-white/10 divide-y divide-white/[0.06] overflow-hidden shrink-0">
          <div className="px-4 py-3 flex items-center justify-between gap-4">
            <div className="flex items-center gap-2.5 min-w-0">
              <Terminal className="w-4 h-4 text-zinc-300 shrink-0" />
              <div className="min-w-0">
                <div className="text-xs font-semibold text-white">Developer Logs</div>
                <div className="text-[10px] text-zinc-400 truncate">
                  Open a dedicated real-time terminal window for live core & TUN logs
                </div>
              </div>
            </div>
            <button
              type="button"
              onClick={() => void AppService.OpenDeveloperLogsWindow()}
              className="px-3.5 py-1.5 rounded-xl bg-white/[0.08] hover:bg-white/[0.15] border border-white/15 text-white text-xs font-medium shrink-0 flex items-center gap-1.5 cursor-pointer transition-colors"
            >
              <Terminal className="w-3 h-3" />
              <span>Open Logs</span>
            </button>
          </div>

          <div className="px-4 py-3 flex items-center justify-between gap-4">
            <div className="flex items-center gap-2.5 min-w-0">
              <Zap className="w-4 h-4 text-zinc-300 shrink-0" />
              <div className="min-w-0">
                <div className="text-xs font-semibold text-white">
                  Performance Mode (Hide & Flush RAM)
                </div>
                <div className="text-[10px] text-zinc-400 truncate">
                  Frees WebView2 & Go memory pages and minimizes the application to System Tray
                </div>
              </div>
            </div>
            <button
              type="button"
              onClick={() => AppService.HideWindow()}
              className="px-3.5 py-1.5 rounded-xl bg-white/[0.08] hover:bg-white/[0.15] border border-white/15 text-white text-xs font-medium shrink-0 cursor-pointer transition-colors"
            >
              Enter Mode
            </button>
          </div>

          <div className="px-4 py-3 flex items-center justify-between gap-4">
            <div className="flex items-center gap-2.5 min-w-0">
              <Github className="w-4 h-4 text-white shrink-0" />
              <div className="min-w-0">
                <div className="text-xs font-semibold text-white">Report an Issue on GitHub</div>
                <div className="text-[10px] text-zinc-400 truncate">
                  Open a bug report or feature discussion on GitHub
                </div>
              </div>
            </div>
            <button
              type="button"
              onClick={() => openExternalUrl('https://github.com/devlsam/Byp/issues')}
              className="px-3.5 py-1.5 rounded-xl bg-white hover:bg-zinc-200 text-black text-xs font-semibold will-change-transform transition-transform duration-150 active:scale-95 shadow-sm flex items-center gap-1.5 cursor-pointer shrink-0"
            >
              <span>GitHub</span>
              <ChevronRight className="w-3 h-3 text-black stroke-[2.5]" />
            </button>
          </div>
        </div>

        {/* Software Updates & Version */}
        <UpdatesSettingsCard
          appVersion={updater.appVersion}
          autoCheckEnabled={autoCheckEnabled}
          autoCheckHours={autoCheckHours}
          isChecking={updater.isChecking}
          isUpdating={updater.isUpdating}
          downloadProgress={updater.downloadProgress}
          updateStatus={updater.updateStatus}
          skippedVersion={updater.skippedVersion}
          onToggleAutoCheckUpdates={() => void handleToggleAutoCheckUpdates()}
          onChangeAutoCheckHours={(h) => void handleChangeAutoCheckHours(h)}
          onCheckUpdates={updater.checkForUpdates}
          onDownloadUpdate={updater.downloadUpdate}
          onRestartApp={updater.restartApp}
          onResetSkippedVersion={updater.resetSkippedVersion}
        />

        {/* COMPACT BOTTOM GITHUB CARD (unchanged < 768px) */}
        <div className="flex md:hidden modern-surface rounded-2xl p-3.5 border border-white/10 items-center justify-between gap-2">
          <div className="flex items-center space-x-2.5 min-w-0">
            <div className="w-8 h-8 rounded-xl bg-white/10 border border-white/15 flex items-center justify-center shrink-0">
              <Github className="w-4 h-4 text-white" />
            </div>
            <div className="min-w-0">
              <div className="text-xs font-semibold text-white truncate">
                Report an Issue on GitHub
              </div>
              <div className="text-[10px] text-zinc-400 truncate">
                Open a bug report or feature discussion on GitHub
              </div>
            </div>
          </div>
          <button
            type="button"
            onClick={() => openExternalUrl('https://github.com/devlsam/Byp/issues')}
            className="px-3 py-1.5 rounded-xl bg-white hover:bg-zinc-200 text-black text-xs font-semibold will-change-transform transition-transform duration-150 active:scale-95 shadow-sm flex items-center space-x-1.5 cursor-pointer shrink-0"
          >
            <span>GitHub</span>
            <ChevronRight className="w-3 h-3 text-black stroke-[2.5]" />
          </button>
        </div>
      </div>
    );
  }
);

SettingsTab.displayName = 'SettingsTab';
