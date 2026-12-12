import { useState, useRef, useCallback } from 'react';
import { AppService } from '../../bindings/changeme';
import type { Settings } from '../../bindings/changeme/internal/storage/models';
import { confirmDialog } from '../components/ui/ConfirmModal';
import type { AppSplitTarget } from '../types';

const SYS_GW_KEY = 'split_system_gateway';
const APP_ROUTES_KEY = 'split_app_routes';

interface UseSplitTunnelOptions {
  settingsRef: React.MutableRefObject<Settings>;
  updateSettings: (
    patch: Partial<Settings>,
    opts?: { errorTitle?: string; silentError?: boolean }
  ) => Promise<boolean>;
}

/**
 * Manages Split Tunnel visual flow state, localStorage/settings synchronization,
 * and executable/running-app/preset rule assignment.
 */
export function useSplitTunnel({ settingsRef, updateSettings }: UseSplitTunnelOptions) {
  const [systemGateway, setSystemGateway] = useState<'vpn' | 'direct'>(() => {
    return (localStorage.getItem(SYS_GW_KEY) as 'vpn' | 'direct') || 'vpn';
  });

  const [appRoutes, setAppRoutes] = useState<Record<string, AppSplitTarget>>(() => {
    try {
      const saved = localStorage.getItem(APP_ROUTES_KEY);
      return saved ? JSON.parse(saved) : {};
    } catch {
      return {};
    }
  });

  const systemGatewayRef = useRef(systemGateway);
  systemGatewayRef.current = systemGateway;
  const appRoutesRef = useRef(appRoutes);
  appRoutesRef.current = appRoutes;
  const lastRoutesJsonRef = useRef<string>(JSON.stringify(appRoutes));

  const syncSplitFromSettings = useCallback((nextSettings: Settings) => {
    const savedSys = nextSettings.splitSystemGateway || localStorage.getItem(SYS_GW_KEY);
    const savedRoutesStr = nextSettings.splitAppRoutes || localStorage.getItem(APP_ROUTES_KEY);
    let parsedRoutes: Record<string, string> = {};
    try {
      if (savedRoutesStr) parsedRoutes = JSON.parse(savedRoutesStr);
    } catch {
      // Ignore corrupt cached JSON
    }

    let effectiveSys: 'vpn' | 'direct' =
      savedSys === 'direct' || savedSys === 'vpn' ? savedSys : 'vpn';
    if (!savedSys && nextSettings.splitTunnelMode) {
      effectiveSys = nextSettings.splitTunnelMode === 'whitelist' ? 'direct' : 'vpn';
    }

    const ghostSet = new Set(
      (nextSettings.splitGhostLaneApps || []).map((p) => p.toLowerCase())
    );
    const appsList = nextSettings.splitTunnelApps || [];
    const currentRoutes: Record<string, AppSplitTarget> = {};
    appsList.forEach((a) => {
      const raw = parsedRoutes[a];
      let normalized: AppSplitTarget;
      if (raw === 'vpn' || raw === 'direct' || raw === 'ghost_lane') {
        normalized = raw;
      } else if (ghostSet.has(a.toLowerCase())) {
        normalized = 'ghost_lane';
      } else {
        normalized = effectiveSys === 'vpn' ? 'direct' : 'vpn';
      }
      if (effectiveSys === 'direct' && normalized === 'ghost_lane') {
        normalized = 'direct';
      }
      currentRoutes[a] = normalized;
    });

    const nextRoutesJson = JSON.stringify(currentRoutes);
    if (systemGatewayRef.current !== effectiveSys) {
      systemGatewayRef.current = effectiveSys;
      setSystemGateway(effectiveSys);
    }
    if (lastRoutesJsonRef.current !== nextRoutesJson) {
      lastRoutesJsonRef.current = nextRoutesJson;
      appRoutesRef.current = currentRoutes;
      setAppRoutes(currentRoutes);
      localStorage.setItem(APP_ROUTES_KEY, nextRoutesJson);
    }
    localStorage.setItem(SYS_GW_KEY, effectiveSys);
  }, []);

  const applyVisualRouting = useCallback(
    async (
      newSystemGateway: 'vpn' | 'direct',
      newAppRoutes: Record<string, AppSplitTarget>,
      appsList: string[]
    ) => {
      const prevSystemGateway = systemGatewayRef.current;
      const prevAppRoutes = appRoutesRef.current;
      const prevSerializedRoutes = lastRoutesJsonRef.current;

      const effectiveRoutes: Record<string, AppSplitTarget> = {};
      for (const [key, val] of Object.entries(newAppRoutes)) {
        effectiveRoutes[key] =
          newSystemGateway === 'direct' && val === 'ghost_lane' ? 'direct' : val;
      }

      const serializedRoutes = JSON.stringify(effectiveRoutes);
      systemGatewayRef.current = newSystemGateway;
      appRoutesRef.current = effectiveRoutes;
      lastRoutesJsonRef.current = serializedRoutes;
      setSystemGateway(newSystemGateway);
      setAppRoutes(effectiveRoutes);
      localStorage.setItem(SYS_GW_KEY, newSystemGateway);
      localStorage.setItem(APP_ROUTES_KEY, serializedRoutes);

      let backendMode: 'all' | 'whitelist' | 'blacklist' = 'all';
      let backendApps: string[] = [];
      let ghostLaneApps: string[] = [];

      if (newSystemGateway === 'direct') {
        backendMode = 'whitelist';
        backendApps = appsList.filter((a) => (effectiveRoutes[a] || 'vpn') === 'vpn');
      } else {
        const directApps = appsList.filter((a) => (effectiveRoutes[a] || 'vpn') === 'direct');
        ghostLaneApps = appsList.filter((a) => effectiveRoutes[a] === 'ghost_lane');
        if (directApps.length > 0) {
          backendMode = 'blacklist';
          backendApps = directApps;
        }
      }

      const ok = await updateSettings(
        {
          splitTunnelMode: backendMode,
          splitTunnelApps: appsList,
          splitDriverApps: backendApps,
          splitGhostLaneApps: ghostLaneApps,
          splitSystemGateway: newSystemGateway,
          splitAppRoutes: serializedRoutes,
        },
        { errorTitle: 'Split Tunnel Rule Error' }
      );
      if (!ok) {
        systemGatewayRef.current = prevSystemGateway;
        appRoutesRef.current = prevAppRoutes;
        lastRoutesJsonRef.current = prevSerializedRoutes;
        setSystemGateway(prevSystemGateway);
        setAppRoutes(prevAppRoutes);
        localStorage.setItem(SYS_GW_KEY, prevSystemGateway);
        localStorage.setItem(APP_ROUTES_KEY, prevSerializedRoutes);
      }
    },
    [updateSettings]
  );

  const appendAppPath = useCallback(
    async (pathToAdd: string, matchAgainstName?: string) => {
      const currentApps = settingsRef.current.splitTunnelApps || [];
      const baseName = matchAgainstName || pathToAdd.split(/[\\/]/).pop() || pathToAdd;
      const alreadyExists = currentApps.some(
        (a) =>
          a.toLowerCase() === pathToAdd.toLowerCase() ||
          a.toLowerCase() === baseName.toLowerCase()
      );
      if (alreadyExists) return;

      const updatedApps = [...currentApps, pathToAdd];
      const sysGw = systemGatewayRef.current;
      const defaultRoute: AppSplitTarget = sysGw === 'vpn' ? 'direct' : 'vpn';
      const updatedRoutes = { ...appRoutesRef.current, [pathToAdd]: defaultRoute };
      await applyVisualRouting(sysGw, updatedRoutes, updatedApps);
    },
    [applyVisualRouting, settingsRef]
  );

  const handleSelectExe = useCallback(async () => {
    try {
      const selected = await AppService.SelectAppExecutable();
      if (!selected) return;
      await appendAppPath(selected);
    } catch (err: any) {
      console.error('File Selection Error', err);
    }
  }, [appendAppPath]);

  const handleAddRunningApp = useCallback(
    async (app: { name: string; path: string }) => {
      try {
        await appendAppPath(app.path, app.name);
      } catch (err: any) {
        console.error('Failed to add running app', err);
      }
    },
    [appendAppPath]
  );

  const handleAddPreset = useCallback(
    async (preset: { name: string; exe: string }) => {
      try {
        const currentApps = settingsRef.current.splitTunnelApps || [];
        const already = currentApps.some(
          (a) =>
            a.toLowerCase().includes(preset.exe.toLowerCase()) ||
            a.toLowerCase().includes(preset.name.toLowerCase())
        );
        if (already) return;

        let targetPath = preset.exe;
        try {
          const resolved = await AppService.ResolveAppExecutable(preset.exe);
          if (resolved) targetPath = resolved;
        } catch {
          // Fallback to bare exe name when resolution fails
        }

        await appendAppPath(targetPath, preset.exe);
      } catch (err: any) {
        console.error('Failed to add preset', err);
      }
    },
    [appendAppPath, settingsRef]
  );

  const handleClearAllApps = useCallback(async () => {
    const currentApps = settingsRef.current.splitTunnelApps || [];
    if (currentApps.length === 0) return;
    const ok = await confirmDialog.ask({
      title: 'Clear Application Rules',
      message: `Are you sure you want to remove all ${currentApps.length} configured application rules?`,
      confirmText: 'Clear All',
      cancelText: 'Cancel',
      isDestructive: true,
      icon: 'trash',
    });
    if (ok) {
      await applyVisualRouting(systemGatewayRef.current, {}, []);
    }
  }, [applyVisualRouting, settingsRef]);

  return {
    systemGateway,
    appRoutes,
    syncSplitFromSettings,
    applyVisualRouting,
    handleSelectExe,
    handleAddRunningApp,
    handleAddPreset,
    handleClearAllApps,
  };
}

