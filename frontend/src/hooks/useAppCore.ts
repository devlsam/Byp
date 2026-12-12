import { useState, useEffect, useRef, useCallback } from 'react';
import { Events } from '@wailsio/runtime';
import { AppService } from '../../bindings/changeme';
import type { Profile, Settings, Subscription } from '../../bindings/changeme/internal/storage/models';
import { toast } from '../components/ui/Toaster';
import { confirmDialog } from '../components/ui/ConfirmModal';
import { DEFAULT_TUN_SETTINGS } from '../components/tabs/tun/tunConfig';
import { playVpnToggleSound } from '../utils/soundEffects';

const DEFAULT_SETTINGS: Settings = {
  mode: 'tun',
  socksPort: 10808,
  httpPort: 10809,
  upstreamHost: '127.0.0.1',
  upstreamPort: 10808,
  selectedProfileId: '',
  autoConnect: false,
  autoStart: true,
  autoCheckUpdates: true,
  autoCheckUpdatesConfigured: true,
  autoCheckUpdateHours: 4,
  dnsProvider: 'cloudflare',
  primaryDns: '1.1.1.1',
  secondaryDns: '1.0.0.1',
  splitTunnelMode: 'all',
  splitTunnelApps: [],
  tunConfigured: true,
  tunConfigVersion: 2,
  tunEngine: DEFAULT_TUN_SETTINGS.tunEngine!,
  tunMtu: DEFAULT_TUN_SETTINGS.tunMtu!,
  zeltunBlockQuic: DEFAULT_TUN_SETTINGS.zeltunBlockQuic!,
  zeltunMssClamp: DEFAULT_TUN_SETTINGS.zeltunMssClamp!,
  zeltunTcpMss: DEFAULT_TUN_SETTINGS.zeltunTcpMss!,
  zeltunSniSniff: DEFAULT_TUN_SETTINGS.zeltunSniSniff!,
  zeltunBypassLan: DEFAULT_TUN_SETTINGS.zeltunBypassLan!,
  zeltunGamingQos: DEFAULT_TUN_SETTINGS.zeltunGamingQos!,
  zeltunCleanDns: DEFAULT_TUN_SETTINGS.zeltunCleanDns!,
  zeltunStrictLeak: DEFAULT_TUN_SETTINGS.zeltunStrictLeak!,
  zeltunEnableNrpt: DEFAULT_TUN_SETTINGS.zeltunEnableNrpt!,
  zeltunBlockIpv6: DEFAULT_TUN_SETTINGS.zeltunBlockIpv6!,
  zeltunUdpTimeoutSec: DEFAULT_TUN_SETTINGS.zeltunUdpTimeoutSec!,
  zeltunRingMb: DEFAULT_TUN_SETTINGS.zeltunRingMb!,
  ghostLanePluginEnabled: false,
  windowExpanded: true,
  windowExpandedConfigured: true,
  analyticsEnabled: false,
};

interface UseAppCoreOptions {
  onSyncSplitFromSettings?: (settings: Settings) => void;
  onProfilePingSettled?: (profileId: string) => void;
}

/**
 * Core application state, Wails IPC synchronization, single-flight VPN reconciler,
 * unified optimistic settings persistence, and global error reporting.
 */
export function useAppCore({
  onSyncSplitFromSettings,
  onProfilePingSettled,
}: UseAppCoreOptions = {}) {
  const [connected, setConnected] = useState<boolean>(false);
  const [connectedAt, setConnectedAt] = useState<number | null>(null);
  const [activeProfileId, setActiveProfileId] = useState<string>('');
  const [selectedProfileId, setSelectedProfileId] = useState<string>('');
  const [mode, setMode] = useState<string>('tun');
  const [activeTunBackend, setActiveTunBackend] = useState<string>('');
  const [connectionPing, setConnectionPing] = useState<number | null>(null);
  const [connectionPingHost, setConnectionPingHost] = useState<string>('');
  const [pingingConnection, setPingingConnection] = useState<boolean>(false);
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [subscriptions, setSubscriptions] = useState<Subscription[]>([]);
  const [settings, setSettings] = useState<Settings>(DEFAULT_SETTINGS);

  const settingsRef = useRef(settings);
  settingsRef.current = settings;
  const connectedRef = useRef(connected);
  connectedRef.current = connected;
  const activeProfileIdRef = useRef(activeProfileId);
  activeProfileIdRef.current = activeProfileId;
  const selectedProfileIdRef = useRef(selectedProfileId);
  selectedProfileIdRef.current = selectedProfileId;
  const modeRef = useRef(mode);
  modeRef.current = mode;
  const profilesRef = useRef(profiles);
  profilesRef.current = profiles;
  const subscriptionsRef = useRef(subscriptions);
  subscriptionsRef.current = subscriptions;

  const onSyncSplitRef = useRef(onSyncSplitFromSettings);
  onSyncSplitRef.current = onSyncSplitFromSettings;
  const onProfilePingSettledRef = useRef(onProfilePingSettled);
  onProfilePingSettledRef.current = onProfilePingSettled;

  const desiredVpnTargetRef = useRef<{
    connected: boolean;
    profileId: string;
    mode: string;
  } | null>(null);
  const vpnSyncRunningRef = useRef<boolean>(false);

  const refreshData = useCallback(async (): Promise<Subscription[]> => {
    try {
      const [state, pList, sList] = await Promise.all([
        AppService.GetState(),
        AppService.GetProfiles(),
        AppService.GetSubscriptions(),
      ]);

      const safeProfiles = pList || [];
      const safeSubs = sList || [];
      const nextMode = state.activeMode || state.settings?.mode || 'tun';

      if (!vpnSyncRunningRef.current) {
        connectedRef.current = state.connected;
        activeProfileIdRef.current = state.activeProfileId;
        modeRef.current = nextMode;
        setConnected((prev) => (prev === state.connected ? prev : state.connected));
        setConnectedAt((prev) => (state.connected ? prev ?? Date.now() : null));
        setActiveProfileId((prev) =>
          prev === state.activeProfileId ? prev : state.activeProfileId
        );
        setMode((prev) => (prev === nextMode ? prev : nextMode));
        const nextBackend = state.activeTunBackend || '';
        setActiveTunBackend((prev) => (prev === nextBackend ? prev : nextBackend));
        if (!state.connected) {
          setConnectionPing(null);
          setConnectionPingHost('');
          setPingingConnection(false);
        }
      }

      if (state.settings) {
        settingsRef.current = state.settings;
        setSettings(state.settings);
        if (!selectedProfileIdRef.current && state.settings.selectedProfileId) {
          const nextSel = state.settings.selectedProfileId;
          selectedProfileIdRef.current = nextSel;
          setSelectedProfileId((prev) => (prev === nextSel ? prev : nextSel));
        }
        onSyncSplitRef.current?.(state.settings);
      }

      profilesRef.current = safeProfiles;
      setProfiles(safeProfiles);
      const selectedStillExists =
        !!selectedProfileIdRef.current &&
        safeProfiles.some((p) => p.id === selectedProfileIdRef.current);
      if (!selectedStillExists) {
        const fallbackId =
          (state.settings?.selectedProfileId &&
          safeProfiles.some((p) => p.id === state.settings?.selectedProfileId)
            ? state.settings.selectedProfileId
            : safeProfiles[0]?.id) || '';
        selectedProfileIdRef.current = fallbackId;
        setSelectedProfileId((prev) => (prev === fallbackId ? prev : fallbackId));
      }

      subscriptionsRef.current = safeSubs;
      setSubscriptions(safeSubs);
      return safeSubs;
    } catch (err) {
      console.error('Failed to load state:', err);
      return [];
    }
  }, []);

  useEffect(() => {
    const unbindPing = Events.On('profile:ping', (event: any) => {
      if (event?.data) {
        const { id, ping } = event.data;
        setProfiles((prev) => prev.map((p) => (p.id === id ? { ...p, ping } : p)));
        onProfilePingSettledRef.current?.(id);
      }
    });

    const unbindVpnStatus = Events.On('vpn:status', (event: any) => {
      if (!event?.data || vpnSyncRunningRef.current) return;
      const status = event.data;
      const nextConnected = Boolean(status.connected);
      connectedRef.current = nextConnected;
      setConnected(nextConnected);
      setConnectedAt((prev) => (nextConnected ? prev ?? Date.now() : null));
      if (status.activeProfileId) {
        activeProfileIdRef.current = status.activeProfileId;
        selectedProfileIdRef.current = status.activeProfileId;
        setActiveProfileId(status.activeProfileId);
        setSelectedProfileId(status.activeProfileId);
      } else if (!nextConnected) {
        activeProfileIdRef.current = '';
        setActiveProfileId('');
      }
      if (status.activeMode) {
        modeRef.current = status.activeMode;
        setMode(status.activeMode);
      }
      setActiveTunBackend(nextConnected ? status.activeTunBackend || '' : '');
      if (!nextConnected) {
        setConnectionPing(null);
        setConnectionPingHost('');
        setPingingConnection(false);
      }
    });

    const unbindConnectionPing = Events.On('connection:ping', (event: any) => {
      if (!event?.data) return;
      if (!connectedRef.current) {
        setConnectionPing(null);
        setConnectionPingHost('');
        setPingingConnection(false);
        return;
      }
      setConnectionPing(typeof event.data.ping === 'number' ? event.data.ping : -1);
      setConnectionPingHost(event.data.host || '');
      setPingingConnection(false);
    });

    return () => {
      unbindPing();
      unbindVpnStatus();
      unbindConnectionPing();
    };
  }, []);

  // Privacy-safe global UI runtime error forwarding (scrubbed and SHA-256 hashed in Go backend).
  useEffect(() => {
    const handleWindowError = (event: ErrorEvent) => {
      void AppService.ReportFrontendError({
        source: 'window_error',
        name: event.error?.name || 'Error',
        message: event.error?.message || event.message || 'window_error',
        component: 'window',
      }).catch(() => {});
    };

    const handleUnhandledRejection = (event: PromiseRejectionEvent) => {
      const reason = event.reason as any;
      void AppService.ReportFrontendError({
        source: 'unhandled_rejection',
        name: reason?.name || 'UnhandledRejection',
        message: typeof reason === 'string' ? reason : reason?.message || 'unhandled_rejection',
        component: 'window',
      }).catch(() => {});
    };

    window.addEventListener('error', handleWindowError);
    window.addEventListener('unhandledrejection', handleUnhandledRejection);
    return () => {
      window.removeEventListener('error', handleWindowError);
      window.removeEventListener('unhandledrejection', handleUnhandledRejection);
    };
  }, []);

  const updateSettings = useCallback(
    async (
      patch: Partial<Settings>,
      opts?: { errorTitle?: string; silentError?: boolean }
    ): Promise<boolean> => {
      const prev = settingsRef.current;
      const next: Settings = { ...prev, ...patch, tunConfigured: true, tunConfigVersion: 2 };
      settingsRef.current = next;
      setSettings(next);
      try {
        await AppService.SaveSettings(next);
        return true;
      } catch (err: any) {
        settingsRef.current = prev;
        setSettings(prev);
        if (!opts?.silentError) {
          toast.error(opts?.errorTitle || 'Failed to Save Settings', err?.message || String(err));
        }
        return false;
      }
    },
    []
  );

  // Coalescing single-flight reconciler prevents rapid Connect/Disconnect/Mode clicks from queuing out-of-order RPCs
  const enqueueVpnTarget = useCallback(
    async (target: { connected: boolean; profileId: string; mode: string }) => {
      desiredVpnTargetRef.current = target;
      if (vpnSyncRunningRef.current) return;

      vpnSyncRunningRef.current = true;
      try {
        while (desiredVpnTargetRef.current !== null) {
          const next = desiredVpnTargetRef.current;
          desiredVpnTargetRef.current = null;

          if (next.connected) {
            try {
              await AppService.Connect(next.profileId, next.mode);
            } catch (err: any) {
              if (desiredVpnTargetRef.current === null) {
                connectedRef.current = false;
                activeProfileIdRef.current = '';
                setConnected(false);
                setConnectedAt(null);
                setActiveProfileId('');
                setActiveTunBackend('');
                setConnectionPing(null);
                setConnectionPingHost('');
                setPingingConnection(false);
                toast.error('Connection Failed', err?.message || String(err));
              }
            }
          } else {
            try {
              await AppService.Disconnect();
            } catch (err: any) {
              if (desiredVpnTargetRef.current === null) {
                toast.error('Disconnect Error', err?.message || String(err));
              }
            }
          }
        }
      } finally {
        vpnSyncRunningRef.current = false;
        await refreshData();
      }
    },
    [refreshData]
  );

  const handleToggleConnect = useCallback((soundDelayMs?: number) => {
    const currentMode = modeRef.current;
    const currentlyConnected = connectedRef.current;
    const isUpstream = currentMode === 'upstream';
    const targetId = isUpstream
      ? ''
      : selectedProfileIdRef.current || profilesRef.current[0]?.id || '';

    if (!isUpstream && !targetId && !currentlyConnected) {
      toast.error('No Config Selected', 'Please select or add a configuration profile first.');
      return;
    }

    const nextState = !currentlyConnected;
    const delayMs =
      typeof soundDelayMs === 'number' && Number.isFinite(soundDelayMs) ? soundDelayMs : 0;
    playVpnToggleSound(nextState, { delayMs });
    connectedRef.current = nextState;
    setConnected(nextState);
    if (nextState) {
      activeProfileIdRef.current = targetId;
      setConnectedAt(Date.now());
      setActiveProfileId(targetId);
      setConnectionPing(null);
      setConnectionPingHost('');
      setPingingConnection(true);
    } else {
      activeProfileIdRef.current = '';
      setConnectedAt(null);
      setActiveProfileId('');
      setConnectionPing(null);
      setConnectionPingHost('');
      setPingingConnection(false);
    }

    void enqueueVpnTarget({
      connected: nextState,
      profileId: targetId,
      mode: currentMode,
    });
  }, [enqueueVpnTarget]);

  const handleSelectQuickProfile = useCallback(
    (id: string) => {
      selectedProfileIdRef.current = id;
      setSelectedProfileId(id);
      if (connectedRef.current) {
        activeProfileIdRef.current = id;
        setActiveProfileId(id);
        setConnectionPing(null);
        setConnectionPingHost('');
        setPingingConnection(true);
        void enqueueVpnTarget({
          connected: true,
          profileId: id,
          mode: modeRef.current,
        });
      }
    },
    [enqueueVpnTarget]
  );

  const handleSelectConfigProfile = useCallback((id: string) => {
    selectedProfileIdRef.current = id;
    setSelectedProfileId(id);
  }, []);

  const handleConnectProfile = useCallback(
    (id: string) => {
      if (connectedRef.current && activeProfileIdRef.current === id) {
        playVpnToggleSound(false);
        connectedRef.current = false;
        activeProfileIdRef.current = '';
        setConnected(false);
        setConnectedAt(null);
        setActiveProfileId('');
        setConnectionPing(null);
        setConnectionPingHost('');
        setPingingConnection(false);
        void enqueueVpnTarget({
          connected: false,
          profileId: '',
          mode: modeRef.current,
        });
        return;
      }

      const targetMode = modeRef.current === 'upstream' ? 'tun' : modeRef.current;
      if (targetMode !== modeRef.current) {
        modeRef.current = targetMode;
        setMode(targetMode);
      }

      const wasConnected = connectedRef.current;
      selectedProfileIdRef.current = id;
      setSelectedProfileId(id);
      connectedRef.current = true;
      activeProfileIdRef.current = id;
      setConnected(true);
      setConnectedAt(Date.now());
      setActiveProfileId(id);
      setConnectionPing(null);
      setConnectionPingHost('');
      setPingingConnection(true);
      if (!wasConnected) {
        playVpnToggleSound(true);
      }

      void enqueueVpnTarget({
        connected: true,
        profileId: id,
        mode: targetMode,
      });
    },
    [enqueueVpnTarget]
  );

  const handleModeChange = useCallback(
    (newMode: string) => {
      modeRef.current = newMode;
      setMode(newMode);
      void updateSettings({ mode: newMode }, { silentError: true });

      const modeLabels: Record<string, { title: string; desc: string }> = {
        tun: {
          title: 'TUN Mode Activated',
          desc: 'Built-in Xray + Wintun virtual adapter routing traffic',
        },
        upstream: {
          title: 'Upstream Proxy Mode',
          desc: 'TUN & Split Tunnel connected directly to external SOCKS5 client',
        },
        proxy: { title: 'System Proxy Enabled', desc: 'Windows HTTP/SOCKS system proxy configured' },
        core: { title: 'Core Mode Selected', desc: 'Built-in Xray running on local inbound ports only' },
      };
      const info = modeLabels[newMode] || {
        title: 'Mode Changed',
        desc: `Operating mode set to ${newMode.toUpperCase()}`,
      };
      toast.info(info.title, info.desc);

      if (connectedRef.current) {
        if (newMode === 'upstream') {
          activeProfileIdRef.current = '';
          setActiveProfileId('');
          setConnectionPing(null);
          setConnectionPingHost('');
          setPingingConnection(true);
          void enqueueVpnTarget({ connected: true, profileId: '', mode: 'upstream' });
          return;
        }
        const targetId =
          activeProfileIdRef.current ||
          selectedProfileIdRef.current ||
          profilesRef.current[0]?.id ||
          '';
        if (!targetId) {
          connectedRef.current = false;
          activeProfileIdRef.current = '';
          setConnected(false);
          setConnectedAt(null);
          setActiveProfileId('');
          setConnectionPing(null);
          setConnectionPingHost('');
          setPingingConnection(false);
          void enqueueVpnTarget({ connected: false, profileId: '', mode: newMode });
          toast.info('Select a Config', 'Choose a config profile to connect in this mode.');
          return;
        }
        activeProfileIdRef.current = targetId;
        setActiveProfileId(targetId);
        setConnectionPing(null);
        setConnectionPingHost('');
        setPingingConnection(true);
        void enqueueVpnTarget({ connected: true, profileId: targetId, mode: newMode });
      }
    },
    [enqueueVpnTarget, updateSettings]
  );

  const handleSwitchToTun = useCallback(() => {
    handleModeChange('tun');
  }, [handleModeChange]);

  const handleResetNetwork = useCallback(async () => {
    const ok = await confirmDialog.ask({
      title: 'Reset Network',
      message:
        'This will reset Windows system proxy and flush all virtual TUN routing tables. Continue?',
      confirmText: 'Reset Network',
      cancelText: 'Cancel',
      isDestructive: true,
      icon: 'warning',
    });
    if (!ok) return;

    try {
      desiredVpnTargetRef.current = null;
      connectedRef.current = false;
      activeProfileIdRef.current = '';
      setConnected(false);
      setConnectedAt(null);
      setActiveProfileId('');
      setConnectionPing(null);
      setConnectionPingHost('');
      setPingingConnection(false);
      await AppService.ResetNetwork();
      await refreshData();
    } catch (err: any) {
      console.error('Reset Failed', err);
    }
  }, [refreshData]);

  const handlePingConnection = useCallback(async () => {
    if (!connectedRef.current) return;
    setPingingConnection(true);
    try {
      const res = await AppService.PingConnection();
      if (connectedRef.current) {
        setConnectionPing(typeof res?.ping === 'number' ? res.ping : -1);
        setConnectionPingHost(res?.host || '');
      }
    } catch {
      if (connectedRef.current) {
        setConnectionPing(-1);
      }
    } finally {
      setPingingConnection(false);
    }
  }, []);

  return {
    connected,
    connectedAt,
    activeProfileId,
    selectedProfileId,
    setSelectedProfileId,
    selectedProfileIdRef,
    mode,
    activeTunBackend,
    connectionPing,
    connectionPingHost,
    pingingConnection,
    handlePingConnection,
    profiles,
    setProfiles,
    profilesRef,
    subscriptions,
    subscriptionsRef,
    settings,
    settingsRef,
    refreshData,
    updateSettings,
    handleToggleConnect,
    handleSelectQuickProfile,
    handleSelectConfigProfile,
    handleConnectProfile,
    handleModeChange,
    handleSwitchToTun,
    handleResetNetwork,
  };
}

