import { useState, useEffect, useRef, useCallback } from 'react';
import { Events, Updater } from '@wailsio/runtime';
import { AppService } from '../../bindings/changeme';
import type { UpdateInfo } from '../../bindings/changeme/models';
import { toast } from '../components/ui/Toaster';
import { loading } from '../components/ui/LoadingOverlay';

export type UpdateStatusState = {
  type: 'available' | 'latest' | 'downloading' | 'ready' | 'error';
  message: string;
  version?: string;
} | null;

const SKIP_UPDATE_KEY = 'byp_skip_update_version';

/**
 * Single source of truth for app version, update checks, and Updater.Events lifecycle.
 */
export function useAppUpdater() {
  const [appVersion, setAppVersion] = useState<string>('1.0.0');
  const [availableUpdate, setAvailableUpdate] = useState<UpdateInfo | null>(null);
  const [showUpdateModal, setShowUpdateModal] = useState<boolean>(false);
  const [isChecking, setIsChecking] = useState<boolean>(false);
  const [isUpdating, setIsUpdating] = useState<boolean>(false);
  const [downloadProgress, setDownloadProgress] = useState<number>(0);
  const [updateStatus, setUpdateStatus] = useState<UpdateStatusState>(null);
  const [skippedVersion, setSkippedVersion] = useState<string | null>(() =>
    localStorage.getItem(SKIP_UPDATE_KEY)
  );

  const appVersionRef = useRef(appVersion);
  appVersionRef.current = appVersion;

  useEffect(() => {
    AppService.GetAppVersion()
      .then((v) => {
        if (v) setAppVersion(v);
      })
      .catch(() => {});

    // Non-intrusive background update check on launch (staggered after subscription sync)
    const updateCheckTimer = window.setTimeout(async () => {
      try {
        const info = await AppService.CheckForUpdates();
        if (info && info.available) {
          setAvailableUpdate(info);
          setUpdateStatus((prev) => {
            if (prev?.type === 'downloading' || prev?.type === 'ready') return prev;
            return {
              type: 'available',
              message: `New version ${info.version} is available!`,
              version: info.version,
            };
          });
          if (localStorage.getItem(SKIP_UPDATE_KEY) !== info.version) {
            setShowUpdateModal(true);
          }
        }
      } catch (err) {
        console.debug('Background update check skipped/failed:', err);
      }
    }, 6500);

    const unProg = Events.On(Updater.Events.DownloadProgress, (e: any) => {
      if (e?.data && e.data.total > 0) {
        const percent = Math.min(100, Math.round((e.data.written / e.data.total) * 100));
        setDownloadProgress(percent);
        setUpdateStatus((prev) => ({
          type: 'downloading',
          message: `Downloading update (${percent}%)...`,
          version: prev?.version,
        }));
        loading.update({
          title: 'Downloading Update',
          message: 'Fetching release packages from GitHub...',
          progress: percent,
        });
      }
    });

    const unReady = Events.On(Updater.Events.UpdateReady, (e: any) => {
      setIsUpdating(false);
      setDownloadProgress(100);
      setUpdateStatus({
        type: 'ready',
        message: 'Update downloaded! Ready to restart.',
        version: e?.data?.version,
      });
      loading.update({
        title: 'Update Downloaded',
        message: 'Restarting application to apply update...',
        progress: 100,
        successTitle: 'Update Downloaded',
        successHighlight: 'Ready to Apply',
      });
      window.setTimeout(() => {
        AppService.RestartApp().catch(() => {});
      }, 1500);
    });

    const unErr = Events.On(Updater.Events.Error, (e: any) => {
      const msg = e?.data?.message || 'Download/install failed';
      setIsUpdating(false);
      setUpdateStatus({ type: 'error', message: msg });
      loading.hide();
      toast.error('Update Failed', msg);
    });

    return () => {
      clearTimeout(updateCheckTimer);
      unProg();
      unReady();
      unErr();
    };
  }, []);

  const checkForUpdates = useCallback(async () => {
    setIsChecking(true);
    setUpdateStatus(null);
    try {
      const res = await AppService.CheckForUpdates();
      if (res && res.available) {
        setAvailableUpdate(res);
        setUpdateStatus({
          type: 'available',
          message: `New version ${res.version} is available!`,
          version: res.version,
        });
        toast.info(`New version ${res.version} found!`);
      } else {
        const curVer = res?.currentVersion || appVersionRef.current;
        setUpdateStatus({
          type: 'latest',
          message: `You are on the latest version (v${curVer}).`,
        });
        toast.success('Client is up to date.');
      }
    } catch (err: any) {
      setUpdateStatus({
        type: 'error',
        message: err?.message || 'Could not reach GitHub Releases API',
      });
      toast.error('Check failed. Ensure internet connection.');
    } finally {
      setIsChecking(false);
    }
  }, []);

  const downloadUpdate = useCallback(async () => {
    setShowUpdateModal(false);
    setIsUpdating(true);
    setDownloadProgress(0);
    setUpdateStatus((prev) => ({
      type: 'downloading',
      message: 'Starting download from GitHub...',
      version: prev?.version,
    }));
    loading.show({
      title: 'Downloading Update',
      message: 'Fetching release packages from GitHub...',
      variant: 'update',
      progress: 0,
      timeout: 0,
    });
    try {
      await AppService.DownloadAndInstallUpdate();
    } catch (err: any) {
      const msg = err?.message || 'Failed to download update packages';
      loading.hide();
      setIsUpdating(false);
      setUpdateStatus({ type: 'error', message: msg });
      toast.error('Update Failed', msg);
    }
  }, []);

  const restartApp = useCallback(async () => {
    loading.show({
      title: 'Restarting Client',
      message: 'Applying update and launching newest version...',
      variant: 'update',
      progress: 100,
      timeout: 5000,
    });
    try {
      await AppService.RestartApp();
    } catch {
      loading.hide();
      toast.error('Failed to restart automatically');
    }
  }, []);

  const closeUpdateModal = useCallback(
    (dontAskAgain: boolean) => {
      if (dontAskAgain && availableUpdate) {
        localStorage.setItem(SKIP_UPDATE_KEY, availableUpdate.version);
        setSkippedVersion(availableUpdate.version);
        toast.info(
          'Notification Suppressed',
          `Skipping update prompts for ${availableUpdate.version}`
        );
      }
      setShowUpdateModal(false);
    },
    [availableUpdate]
  );

  const resetSkippedVersion = useCallback(() => {
    localStorage.removeItem(SKIP_UPDATE_KEY);
    setSkippedVersion(null);
    toast.info('Auto-update prompt preference reset');
  }, []);

  return {
    appVersion,
    availableUpdate,
    showUpdateModal,
    isChecking,
    isUpdating,
    downloadProgress,
    updateStatus,
    skippedVersion,
    checkForUpdates,
    downloadUpdate,
    restartApp,
    closeUpdateModal,
    resetSkippedVersion,
  };
}

