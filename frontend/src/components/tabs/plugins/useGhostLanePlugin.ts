import { useCallback, useEffect, useRef, useState } from 'react';
import { Events } from '@wailsio/runtime';
import { AppService } from '../../../../bindings/changeme';
import type {
  GhostLanePluginStatus,
  PluginProgressEvent,
} from '../../../../bindings/changeme/internal/plugins/models';
import { toast } from '../../ui/Toaster';
import { confirmDialog } from '../../ui/ConfirmModal';
import { loading } from '../../ui/LoadingOverlay';

const waitMs = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

export function sanitizeGhostLaneText(text?: string): string {
  if (!text) return '';
  return text
    .replace(/mullvad-split-tunnel/gi, 'Ghost Lane')
    .replace(/mullvad\s+split-tunnel/gi, 'Ghost Lane')
    .replace(/mullvad\s+wfp/gi, 'Ghost Lane')
    .replace(/mullvad\s+vpn/gi, 'Ghost Lane')
    .replace(/mullvad/gi, 'Ghost Lane');
}

interface OverlayStage {
  title: string;
  message: string;
  durationMs: number;
  progress: number;
}

interface DriverOverlayActionConfig {
  actionKey: string;
  fn: () => Promise<GhostLanePluginStatus>;
  stages: OverlayStage[];
  timeoutMs?: number;
  successTitle: string;
  successHighlight: string;
  successDesc: (s: GhostLanePluginStatus) => string;
  errorTitle: string;
}

interface UseGhostLanePluginOptions {
  connected: boolean;
  activeTunBackend: string;
  isActive: boolean;
  onSyncState: () => Promise<unknown>;
}

/**
 * Manages Ghost Lane kernel driver status, progress events, and lifecycle actions.
 */
export function useGhostLanePlugin({
  connected,
  activeTunBackend,
  isActive,
  onSyncState,
}: UseGhostLanePluginOptions) {
  const [status, setStatus] = useState<GhostLanePluginStatus | null>(null);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [progress, setProgress] = useState<PluginProgressEvent | null>(null);
  const [actionError, setActionError] = useState<string>('');
  const driverOverlayActiveRef = useRef(false);

  useEffect(() => {
    return () => {
      if (driverOverlayActiveRef.current) {
        driverOverlayActiveRef.current = false;
        loading.hide();
      }
    };
  }, []);

  const refreshStatus = useCallback(async () => {
    try {
      const next = await AppService.GetGhostLanePluginStatus();
      setStatus(next);
    } catch (err: any) {
      setActionError(sanitizeGhostLaneText(err?.message || String(err)));
    }
  }, []);

  useEffect(() => {
    if (isActive) {
      void refreshStatus();
    }
  }, [isActive, connected, activeTunBackend, refreshStatus]);

  useEffect(() => {
    const unbind = Events.On('plugin:progress', (ev: any) => {
      if (!ev?.data) return;
      const p = ev.data as PluginProgressEvent;
      if (p.pluginId === 'ghost-lane') {
        setProgress(p.stage === 'done' || p.stage === 'error' ? null : p);
      }
    });
    return () => {
      unbind();
    };
  }, []);

  const runAction = useCallback(
    async (
      actionKey: string,
      fn: () => Promise<GhostLanePluginStatus>,
      successTitle: string,
      successDesc?: (s: GhostLanePluginStatus) => string
    ) => {
      setBusyAction(actionKey);
      setActionError('');
      try {
        const next = await fn();
        setStatus(next);
        await onSyncState();
        toast.success(successTitle, successDesc ? successDesc(next) : undefined);
      } catch (err: any) {
        const msg = sanitizeGhostLaneText(err?.message || String(err));
        setActionError(msg);
        toast.error(`${successTitle} Failed`, msg);
        await refreshStatus();
      } finally {
        setBusyAction(null);
        setProgress(null);
      }
    },
    [onSyncState, refreshStatus]
  );

  const runDriverOverlayAction = useCallback(
    async ({
      actionKey,
      fn,
      stages,
      timeoutMs = 60000,
      successTitle,
      successHighlight,
      successDesc,
      errorTitle,
    }: DriverOverlayActionConfig) => {
      if (busyAction || stages.length === 0) return;
      setBusyAction(actionKey);
      setActionError('');
      driverOverlayActiveRef.current = true;

      const firstStage = stages[0];
      loading.show({
        variant: 'driver',
        title: firstStage.title,
        message: firstStage.message,
        successTitle,
        successHighlight,
        successMessage: '',
        progress: firstStage.progress,
        timeout: timeoutMs,
      });

      try {
        const tracked = fn();
        tracked.catch(() => {});
        const failFast = tracked.then(
          () => new Promise<never>(() => {}),
          (err) => Promise.reject(err)
        );

        for (let i = 0; i < stages.length - 1; i++) {
          await Promise.race([waitMs(stages[i].durationMs), failFast]);
          const nextStage = stages[i + 1];
          loading.update({
            title: nextStage.title,
            message: nextStage.message,
            progress: nextStage.progress,
          });
        }

        const lastStage = stages[stages.length - 1];
        const [next] = await Promise.all([tracked, waitMs(lastStage.durationMs)]);
        setStatus(next);
        await onSyncState();

        loading.update({
          progress: 100,
          successTitle,
          successHighlight,
          successMessage: successDesc(next),
        });

        await waitMs(1600);
        driverOverlayActiveRef.current = false;
        loading.hide();
      } catch (err: any) {
        driverOverlayActiveRef.current = false;
        loading.hide();
        const msg = sanitizeGhostLaneText(err?.message || String(err));
        setActionError(msg);
        toast.error(`${errorTitle} Failed`, msg);
        await refreshStatus();
      } finally {
        setBusyAction(null);
        setProgress(null);
      }
    },
    [busyAction, onSyncState, refreshStatus]
  );

  const handleDownload = useCallback(async () => {
    if (busyAction) return;
    setBusyAction('download');
    setActionError('');
    driverOverlayActiveRef.current = true;

    loading.show({
      variant: 'driver',
      title: 'Loading Driver',
      message: 'Downloading Ghost Lane package...',
      successTitle: 'Ghost Lane',
      successHighlight: 'Loaded',
      successMessage: '',
      progress: 25,
      timeout: 120000,
    });

    try {
      const [dlStatus] = await Promise.all([
        AppService.DownloadGhostLanePlugin(),
        waitMs(1800),
      ]);
      setStatus(dlStatus);

      if (dlStatus.isElevated) {
        loading.update({
          title: 'Loading Driver',
          message: 'Installing & loading Ghost Lane driver...',
          progress: 70,
        });

        const [installedStatus] = await Promise.all([
          AppService.InstallGhostLanePlugin(),
          waitMs(2000),
        ]);
        setStatus(installedStatus);
        await onSyncState();

        loading.update({
          progress: 100,
          successTitle: 'Ghost Lane',
          successHighlight: 'Loaded',
          successMessage: installedStatus.needsRestart
            ? 'Restart Windows once to finalize driver setup.'
            : 'Driver installed and loaded for TUN routing.',
        });
      } else {
        await onSyncState();
        loading.update({
          progress: 100,
          successTitle: 'Ghost Lane',
          successHighlight: 'Downloaded',
          successMessage: 'Package verified. Restart as Admin to install & load.',
        });
      }

      await waitMs(1600);
      driverOverlayActiveRef.current = false;
      loading.hide();
    } catch (err: any) {
      driverOverlayActiveRef.current = false;
      loading.hide();
      const msg = sanitizeGhostLaneText(err?.message || String(err));
      setActionError(msg);
      toast.error('Ghost Lane Setup Failed', msg);
      await refreshStatus();
    } finally {
      setBusyAction(null);
      setProgress(null);
    }
  }, [busyAction, onSyncState, refreshStatus]);

  const handleInstall = useCallback(() => {
    void runDriverOverlayAction({
      actionKey: 'install',
      fn: () => AppService.InstallGhostLanePlugin(),
      stages: [
        {
          title: 'Loading Driver',
          message: 'Installing signed Ghost Lane driver...',
          durationMs: 2000,
          progress: 30,
        },
        {
          title: 'Loading Driver',
          message: 'Starting Ghost Lane kernel service...',
          durationMs: 2000,
          progress: 75,
        },
      ],
      successTitle: 'Ghost Lane',
      successHighlight: 'Loaded',
      successDesc: (s) =>
        s.needsRestart
          ? 'Restart Windows once to finalize driver setup.'
          : 'Driver is loaded and ready for automatic TUN routing.',
      errorTitle: 'Ghost Lane Install',
    });
  }, [runDriverOverlayAction]);

  const handleLoad = useCallback(() => {
    void runAction(
      'load',
      () => AppService.LoadGhostLanePlugin(),
      'Ghost Lane Loaded',
      (s) =>
        s.activeInTun
          ? 'Kernel driver started and active in TUN.'
          : 'Kernel driver service is running.'
    );
  }, [runAction]);

  const handleUnload = useCallback(() => {
    void runAction(
      'unload',
      () => AppService.UnloadGhostLanePlugin(),
      'Ghost Lane Unloaded',
      () => 'Kernel driver stopped. TUN falls back to Wintun while unloaded.'
    );
  }, [runAction]);

  const handleToggleEnabled = useCallback(() => {
    if (!status || busyAction) return;
    const nextEnabled = !status.enabled;
    void runAction(
      'toggle',
      () => AppService.SetGhostLanePluginEnabled(nextEnabled),
      nextEnabled ? 'Ghost Lane Enabled' : 'Ghost Lane Disabled',
      (s) =>
        s.connected
          ? `Active TUN route: ${s.activeInTun ? 'Ghost Lane' : 'Wintun'}`
          : nextEnabled
            ? 'TUN auto-wakes Ghost Lane on Connect.'
            : 'TUN will use Wintun.'
    );
  }, [busyAction, runAction, status]);

  const handleUninstall = useCallback(async () => {
    const ok = await confirmDialog.ask({
      title: 'Uninstall Ghost Lane?',
      message:
        'This stops and removes the Ghost Lane kernel driver, cleans up its Driver Store package, and deletes downloaded files.',
      confirmText: 'Uninstall',
      cancelText: 'Cancel',
      isDestructive: true,
      icon: 'trash',
    });
    if (!ok) return;

    void runAction(
      'uninstall',
      () => AppService.UninstallGhostLanePlugin(),
      'Ghost Lane Uninstalled',
      () => 'Driver service and staged package files removed.'
    );
  }, [runAction]);

  const handleDeleteFiles = useCallback(async () => {
    const ok = await confirmDialog.ask({
      title: 'Delete Downloaded Package?',
      message: 'Remove the locally staged Ghost Lane driver package files?',
      confirmText: 'Delete Files',
      cancelText: 'Cancel',
      isDestructive: true,
      icon: 'trash',
    });
    if (!ok) return;

    void runAction(
      'delete',
      () => AppService.DeleteGhostLanePluginFiles(),
      'Package Removed'
    );
  }, [runAction]);

  const handleRestartAsAdmin = useCallback(async () => {
    try {
      await AppService.RestartAsAdmin();
    } catch (err: any) {
      toast.error('Elevation Failed', sanitizeGhostLaneText(err?.message || String(err)));
    }
  }, []);

  return {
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
  };
}

