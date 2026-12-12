import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  ObjectUngroup,
  Trash2,
  FolderOpen,
  Cpu,
  Check,
  Monitor,
  Layers,
  Globe,
  Zap,
  Shuffle,
  GhostLaneIcon,
  X,
  ChevronRight,
} from '../../icons';
import { POPULAR_PRESETS } from '../../constants/presets';
import { getAppVisual } from '../../utils/formatters';
import { AppVisualIcon } from '../common/AppVisualIcon';
import { DragWireOverlay } from './split/DragWireOverlay';
import { useSplitWires } from './split/useSplitWires';
import { toast } from '../ui/Toaster';
import { AppService } from '../../../bindings/changeme';
import type { AppSplitTarget } from '../../types';
import type { Settings } from '../../../bindings/changeme/internal/storage/models';

interface SplitTabProps {
  settings: Settings;
  systemGateway: 'vpn' | 'direct';
  appRoutes: Record<string, AppSplitTarget>;
  mode: string;
  activeTunBackend?: string;
  isActive?: boolean;
  onSwitchToTun?: () => void;
  onOpenPlugins?: () => void;
  applyVisualRouting: (
    newSystemGateway: 'vpn' | 'direct',
    newAppRoutes: Record<string, AppSplitTarget>,
    appsList: string[]
  ) => Promise<void>;
  onSelectExe: () => void;
  onOpenRunningApps: () => void;
  onAddPreset: (preset: { name: string; exe: string }) => void;
  onClearAllApps: () => void;
}

const EMPTY_APPS: string[] = [];
const GHOST_LANE_PROMO_KEY = 'byp_ghost_lane_promo_seen';

function isAbsoluteExePath(p: string): boolean {
  const trimmed = p.trim();
  return /^([a-zA-Z]:[\\/]|\\\\[^\\]+\\[^\\]+\\).+\.exe$/i.test(trimmed);
}

/**
 * Visual Flow Split Tunneling tab with interactive drag-and-drop routing and dynamic bezier wires.
 */
export const SplitTab: React.FC<SplitTabProps> = React.memo(({
  settings,
  systemGateway,
  appRoutes,
  mode,
  activeTunBackend = '',
  isActive = true,
  onSwitchToTun,
  onOpenPlugins,
  applyVisualRouting,
  onSelectExe,
  onOpenRunningApps,
  onAddPreset,
  onClearAllApps,
}) => {
  const configuredApps = settings.splitTunnelApps ?? EMPTY_APPS;
  const showGhostLaneGateway = Boolean(
    settings.ghostLanePluginEnabled || activeTunBackend === 'ghost_lane'
  );
  const [showGhostLanePromo, setShowGhostLanePromo] = useState<boolean>(false);

  const dismissGhostLanePromo = useCallback(() => {
    try {
      localStorage.setItem(GHOST_LANE_PROMO_KEY, '1');
    } catch {
      // Ignore storage errors in restricted environments
    }
    setShowGhostLanePromo(false);
  }, []);

  useEffect(() => {
    if (!isActive || showGhostLaneGateway || systemGateway !== 'vpn') return;
    const hasDirectApp = configuredApps.some((a) => (appRoutes[a] || 'direct') === 'direct');
    if (!hasDirectApp) return;
    try {
      if (localStorage.getItem(GHOST_LANE_PROMO_KEY) === '1') return;
    } catch {
      return;
    }
    setShowGhostLanePromo(true);
  }, [isActive, showGhostLaneGateway, systemGateway, configuredApps, appRoutes]);

  useEffect(() => {
    if (!showGhostLanePromo) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') dismissGhostLanePromo();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [showGhostLanePromo, dismissGhostLanePromo]);

  const {
    canvasRef,
    appsScrollRef,
    vpnDotRef,
    directDotRef,
    ghostLaneDotRef,
    systemDotRef,
    appDotRefs,
    dragOverlayRef,
    wirePaths,
    selectedSourceId,
    setSelectedSourceId,
    scheduleWireUpdate,
    handleStartDrag,
    handleCanvasMouseUp,
  } = useSplitWires({
    configuredApps,
    systemGateway,
    appRoutes,
    showGhostLaneGateway,
    isActive,
  });

  const appItems = useMemo(
    () =>
      configuredApps.map((appPath) => ({
        appPath,
        visual: getAppVisual(appPath),
        baseName: appPath.split(/[\\/]/).pop() || appPath,
      })),
    [configuredApps]
  );

  const presetAddedMap = useMemo(() => {
    const lowerApps = configuredApps.map((a) => a.toLowerCase());
    const map: Record<string, boolean> = {};
    for (const p of POPULAR_PRESETS) {
      const exeLower = p.exe.toLowerCase();
      const nameLower = p.name.toLowerCase();
      map[p.id] = lowerApps.some((a) => a.includes(exeLower) || a.includes(nameLower));
    }
    return map;
  }, [configuredApps]);

  const handleToggleSystem = () => {
    const next: 'vpn' | 'direct' = systemGateway === 'vpn' ? 'direct' : 'vpn';
    void applyVisualRouting(next, appRoutes, configuredApps);
  };

  const connectAppToGhostLane = async (appPath: string) => {
    let resolved = appPath;
    if (!isAbsoluteExePath(appPath)) {
      try {
        resolved = await AppService.ResolveAppExecutable(appPath);
      } catch {
        resolved = '';
      }
      if (!resolved) {
        const baseName = appPath.split(/[\\/]/).pop() || appPath;
        toast.info('Locate Executable', `Could not auto-find ${baseName}. Please select its .exe file.`);
        try {
          resolved = await AppService.SelectAppExecutable();
        } catch {
          resolved = '';
        }
        if (!resolved) return;
      }
    }

    let updatedApps = configuredApps;
    const updatedRoutes: Record<string, AppSplitTarget> = { ...appRoutes };
    if (resolved !== appPath) {
      const existsIdx = configuredApps.findIndex((a) => a.toLowerCase() === resolved.toLowerCase());
      if (existsIdx >= 0) {
        updatedApps = configuredApps.filter((a) => a !== appPath);
        resolved = configuredApps[existsIdx];
      } else {
        updatedApps = configuredApps.map((a) => (a === appPath ? resolved : a));
      }
      delete updatedRoutes[appPath];
    }
    updatedRoutes[resolved] = 'ghost_lane';
    await applyVisualRouting(systemGateway, updatedRoutes, updatedApps);
  };

  const handleToggleApp = (appPath: string) => {
    const raw = appRoutes[appPath] || (systemGateway === 'vpn' ? 'direct' : 'vpn');
    const current: AppSplitTarget =
      raw === 'ghost_lane' && (!showGhostLaneGateway || systemGateway !== 'vpn') ? 'direct' : raw;
    if (showGhostLaneGateway && systemGateway === 'vpn' && current === 'direct') {
      void connectAppToGhostLane(appPath);
      return;
    }
    const next: AppSplitTarget = current === 'vpn' ? 'direct' : 'vpn';
    const updated: Record<string, AppSplitTarget> = { ...appRoutes, [appPath]: next };
    void applyVisualRouting(systemGateway, updated, configuredApps);
  };

  const handleConnectToGateway = (target: AppSplitTarget) => {
    if (!selectedSourceId) return;
    if (selectedSourceId === 'system') {
      if (target === 'ghost_lane') {
        toast.info(
          'Per-App Only',
          'Ghost Lane Direct applies to individual .exe applications, not default system traffic.'
        );
        setSelectedSourceId(null);
        handleCanvasMouseUp();
        return;
      }
      void applyVisualRouting(target, appRoutes, configuredApps);
    } else {
      if (target === 'ghost_lane') {
        if (systemGateway !== 'vpn') {
          toast.info(
            'My System Must Use VPN',
            'Ghost Lane Direct bypasses apps from the VPN tunnel. Switch My System to VPN first.'
          );
          setSelectedSourceId(null);
          handleCanvasMouseUp();
          return;
        }
        setSelectedSourceId(null);
        handleCanvasMouseUp();
        void connectAppToGhostLane(selectedSourceId);
        return;
      }
      const updated: Record<string, AppSplitTarget> = { ...appRoutes, [selectedSourceId]: target };
      void applyVisualRouting(systemGateway, updated, configuredApps);
    }
    setSelectedSourceId(null);
    handleCanvasMouseUp();
  };

  const handleRemoveApp = async (appToRemove: string) => {
    try {
      const updatedApps = configuredApps.filter((a) => a !== appToRemove);
      const updatedRoutes = { ...appRoutes };
      delete updatedRoutes[appToRemove];
      if (selectedSourceId === appToRemove) {
        setSelectedSourceId(null);
      }
      await applyVisualRouting(systemGateway, updatedRoutes, updatedApps);
    } catch (err: any) {
      console.error('Failed to remove app', err);
    }
  };

  const isTunMode = mode === 'tun' || mode === 'upstream';

  return (
    <div className="flex-1 min-h-0 flex flex-col p-3.5 space-y-2 overflow-hidden">
      {/* Split Tunnel Header */}
      <div className="flex items-center justify-between gap-2 shrink-0">
        <div className="flex items-center gap-1.5 min-w-0">
          <ObjectUngroup className="w-4 h-4 text-zinc-300 shrink-0" />
          <h2 className="text-sm font-semibold text-white tracking-tight whitespace-nowrap shrink-0">
            Split Tunnel
          </h2>
          {activeTunBackend === 'ghost_lane' && (
            <span
              title="Ghost Lane kernel split-tunneling active. Direct rules require full .exe paths."
              className="inline-flex items-center gap-1 text-[9px] font-mono px-1.5 py-0.5 rounded-md bg-white/10 text-zinc-100 border border-white/15 whitespace-nowrap shrink-0"
            >
              <GhostLaneIcon className="w-3 h-3 text-white shrink-0" />
              <span>Ghost Lane</span>
            </span>
          )}
        </div>
        <div className="flex items-center gap-2 shrink-0">
          {settings.splitTunnelApps && settings.splitTunnelApps.length > 0 && (
            <button
              type="button"
              disabled={!isTunMode}
              onClick={onClearAllApps}
              className="text-[10px] text-zinc-400 hover:text-rose-400 cursor-pointer inline-flex items-center gap-1 whitespace-nowrap shrink-0 disabled:opacity-30 disabled:pointer-events-none"
              title="Clear all configured applications"
            >
              <Trash2 className="w-2.5 h-2.5 shrink-0" />
              <span>Clear</span>
            </button>
          )}
          <span className="text-[10px] text-zinc-400 font-mono whitespace-nowrap shrink-0">
            {settings.splitTunnelApps?.length || 0}{' '}
            {(settings.splitTunnelApps?.length || 0) === 1 ? 'app' : 'apps'}
          </span>
        </div>
      </div>

      {/* TUN Mode Constraint Alert */}
      {!isTunMode && (
        <div className="p-3 rounded-2xl bg-white/[0.04] border border-white/10 flex items-center justify-between shadow-lg shrink-0">
          <div className="flex items-center space-x-2.5">
            <div className="w-8 h-8 rounded-xl bg-white/10 border border-white/15 flex items-center justify-center shrink-0">
              <Shuffle className="w-4 h-4 text-zinc-300" />
            </div>
            <div>
              <div className="flex items-center space-x-1.5">
                <span className="text-xs font-semibold text-white">TUN Mode Required</span>
                <span className="text-[9px] font-mono uppercase bg-white/10 text-zinc-300 px-1.5 py-0.2 rounded border border-white/10">
                  Current: {mode.toUpperCase()}
                </span>
              </div>
              <p className="text-[10px] text-zinc-400 mt-0.5">
                Split tunneling routing is active in TUN and UPSTREAM modes.
              </p>
            </div>
          </div>
          {onSwitchToTun && (
            <button
              type="button"
              onClick={onSwitchToTun}
              className="px-3 py-1.5 rounded-xl bg-white hover:bg-zinc-200 text-black text-xs font-semibold will-change-transform transition-transform duration-150 active:scale-95 shadow-sm flex items-center justify-center shrink-0 cursor-pointer"
            >
              <span>Switch to TUN</span>
            </button>
          )}
        </div>
      )}

      {/* Main interactive area: dimmed and disabled when not in TUN mode */}
      <div
        className={`flex-1 min-h-0 flex flex-col space-y-2 overflow-hidden transition-opacity duration-200 relative ${
          !isTunMode ? 'opacity-40 pointer-events-none select-none' : ''
        }`}
      >
        {/* Sleek, Compact Action Bar */}
        <div className="modern-surface rounded-2xl p-2.5 border border-white/10 shrink-0 space-y-2 md:space-y-0 md:flex md:items-center md:justify-between md:gap-2.5">
          {/* 2-Button Action Bar */}
          <div className="grid grid-cols-2 gap-2 md:flex md:items-center md:shrink-0">
            <button
              type="button"
              onClick={onSelectExe}
              title="Browse and add .exe file from disk"
              className="px-2.5 md:px-3 py-1.5 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] text-zinc-200 hover:text-white border border-white/10 text-[10px] font-medium flex items-center justify-center space-x-1.5 cursor-pointer shadow-sm will-change-transform transition-transform duration-150 active:scale-[0.98]"
            >
              <FolderOpen className="w-3.5 h-3.5 text-zinc-300" />
              <span className="whitespace-nowrap">+ Add .exe</span>
            </button>
            <button
              type="button"
              onClick={onOpenRunningApps}
              title="Pick from currently running applications"
              className="px-2.5 md:px-3 py-1.5 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] text-zinc-200 hover:text-white border border-white/10 text-[10px] font-medium flex items-center justify-center space-x-1.5 cursor-pointer shadow-sm will-change-transform transition-transform duration-150 active:scale-[0.98]"
            >
              <Cpu className="w-3.5 h-3.5 text-zinc-300" />
              <span className="whitespace-nowrap">+ Running Apps</span>
            </button>
          </div>

          {/* Quick-Add Popular Presets Pills */}
          <div className="grid grid-cols-4 gap-1.5 md:flex-1 md:max-w-[310px]">
            {POPULAR_PRESETS.map((p) => {
              const Icon = p.icon;
              const isAdded = Boolean(presetAddedMap[p.id]);
              return (
                <button
                  key={p.id}
                  type="button"
                  disabled={isAdded}
                  onClick={() => onAddPreset(p)}
                  className={`py-1.5 px-1 rounded-lg border text-[9.5px] font-medium flex items-center justify-center space-x-1 ${
                    isAdded
                      ? 'bg-white/[0.02] border-white/5 text-zinc-600 cursor-default opacity-40'
                      : 'bg-white/[0.04] hover:bg-white/[0.09] border-white/10 text-zinc-300 hover:text-white cursor-pointer will-change-transform transition-transform duration-150 active:scale-95'
                  }`}
                  title={isAdded ? `${p.name} added` : `Add ${p.name}`}
                >
                  <Icon className="w-2.5 h-2.5 shrink-0 text-zinc-400" />
                  <span className="whitespace-nowrap">{p.name}</span>
                  {isAdded && <Check className="w-2 h-2 text-zinc-400 shrink-0" />}
                </button>
              );
            })}
          </div>
        </div>

        {/* Visual Flow Canvas */}
        <div
          ref={canvasRef}
          onMouseUp={handleCanvasMouseUp}
          className="canvas-dotted-grid rounded-2xl border border-white/10 flex-1 min-h-0 relative overflow-hidden flex select-none"
          style={{ touchAction: 'none' }}
        >
          {/* SVG Curved Bezier Connecting Wires Overlay */}
          <svg
            className="absolute inset-0 w-full h-full pointer-events-none z-0"
            style={{ contain: 'strict' }}
          >
            <g>
              {wirePaths.map(({ id, target, pathD }) => {
                const isSelected = selectedSourceId === id;
                const strokeColor =
                  target === 'vpn' ? '#ffffff' : target === 'ghost_lane' ? '#34d399' : '#a1a1aa';
                const bgStroke =
                  target === 'vpn'
                    ? isSelected
                      ? 'rgba(255, 255, 255, 0.34)'
                      : 'rgba(255, 255, 255, 0.16)'
                    : target === 'ghost_lane'
                      ? isSelected
                        ? 'rgba(52, 211, 153, 0.36)'
                        : 'rgba(52, 211, 153, 0.18)'
                      : 'rgba(161, 161, 170, 0.1)';

                return (
                  <g key={id}>
                    <path
                      d={pathD}
                      fill="none"
                      stroke={bgStroke}
                      strokeWidth={isSelected ? 5.5 : 4}
                      strokeLinecap="round"
                    />
                    <path
                      d={pathD}
                      fill="none"
                      stroke={strokeColor}
                      strokeWidth={isSelected ? 2.4 : 1.7}
                      className="wire-stroke"
                      strokeLinecap="round"
                    />
                  </g>
                );
              })}

              <DragWireOverlay ref={dragOverlayRef} />
            </g>
          </svg>

          {/* Left Column: Traffic Sources */}
          <div className="w-[204px] md:w-[272px] h-full flex flex-col p-2 md:p-3 z-10 min-h-0">
            {/* Pinned "My System" Node */}
            <div
              onClick={handleToggleSystem}
              onMouseDown={(e) => handleStartDrag('system', e)}
              className={`contain-row h-[48px] mr-4 p-2 rounded-xl relative group cursor-pointer shrink-0 border flex items-center justify-between ${
                selectedSourceId === 'system'
                  ? 'bg-white/[0.12] border-white/75 shadow-[0_0_14px_rgba(255,255,255,0.16)]'
                  : systemGateway === 'vpn'
                    ? 'bg-white/[0.08] border-white/30 shadow-[0_0_12px_rgba(255,255,255,0.06)]'
                    : 'bg-white/[0.03] border-white/10 hover:border-white/20'
              }`}
              title="Click card to toggle route between VPN & Direct"
            >
              <div className="flex items-center space-x-2 min-w-0 flex-1 pr-1.5">
                <div
                  className={`w-6 h-6 rounded-lg flex items-center justify-center shrink-0 border ${
                    systemGateway === 'vpn'
                      ? 'bg-white/10 border-white/25 text-white'
                      : 'bg-white/5 border-white/10 text-zinc-400'
                  }`}
                >
                  <Monitor className="w-3.5 h-3.5" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="text-[10px] font-semibold text-white truncate">My System</div>
                  <div className="text-[8.5px] text-zinc-400 truncate">Default Windows Traffic</div>
                </div>
              </div>

              <div className="shrink-0">
                <span
                  className={`text-[8px] font-mono px-1.5 py-0.5 rounded font-bold uppercase border ${
                    systemGateway === 'vpn'
                      ? 'bg-white text-black border-white'
                      : 'bg-white/10 text-zinc-400 border-white/10'
                  }`}
                >
                  {systemGateway === 'vpn' ? 'VPN' : 'DIRECT'}
                </span>
              </div>

              <div
                ref={systemDotRef}
                className={`absolute -right-1.5 top-1/2 -translate-y-1/2 z-10 w-3 h-3 rounded-full border-2 border-[#0b0c10] shadow-md ${
                  systemGateway === 'vpn' ? 'bg-white ring-2 ring-white/50' : 'bg-zinc-500 ring-2 ring-white/20'
                }`}
              />
            </div>

            {/* Section Divider */}
            <div className="flex items-center justify-between px-1 mr-4 pt-1.5 pb-0.5 shrink-0 text-zinc-500">
              <span className="text-[9px] font-semibold uppercase tracking-wider">Configured Apps</span>
              <span className="text-[9px] font-mono">{configuredApps.length}</span>
            </div>

            {/* Scrollable Configured App Nodes */}
            <div
              ref={appsScrollRef}
              onScroll={scheduleWireUpdate}
              className="flex-1 min-h-0 overflow-y-auto space-y-1.5 py-1 px-1 -mx-1"
            >
              {appItems.length === 0 ? (
                <div className="h-full min-h-[140px] mr-4 flex flex-col items-center justify-center text-center p-3 rounded-xl bg-black/20 border border-white/5 space-y-1 text-zinc-500">
                  <Layers className="w-5 h-5 text-zinc-600 mb-0.5" />
                  <span className="text-[10px] font-medium text-zinc-400">No custom apps</span>
                  <span className="text-[9px] text-zinc-500 leading-tight">
                    Use + Add .exe or quick presets above
                  </span>
                </div>
              ) : (
                appItems.map(({ appPath, visual, baseName }) => {
                  const rawRoute = appRoutes[appPath] || (systemGateway === 'vpn' ? 'direct' : 'vpn');
                  const currentRoute: AppSplitTarget =
                    rawRoute === 'ghost_lane' && (!showGhostLaneGateway || systemGateway !== 'vpn')
                      ? 'direct'
                      : rawRoute;
                  const isVpn = currentRoute === 'vpn';
                  const isGhost = currentRoute === 'ghost_lane';
                  const isSelected = selectedSourceId === appPath;

                  return (
                    <div
                      key={appPath}
                      onClick={() => handleToggleApp(appPath)}
                      onMouseDown={(e) => handleStartDrag(appPath, e)}
                      className={`contain-row h-[46px] mr-4 rounded-xl relative group cursor-pointer border flex items-center justify-between px-2 ${
                        isSelected
                          ? 'bg-white/[0.12] border-white/75 shadow-[0_0_12px_rgba(255,255,255,0.16)] text-white'
                          : isVpn
                            ? 'bg-white/[0.08] border-white/25 hover:border-white/40 text-white'
                            : isGhost
                              ? 'bg-emerald-500/[0.06] border-emerald-400/25 hover:border-emerald-400/45 text-emerald-100'
                              : 'bg-white/[0.03] border-white/10 hover:border-white/20 text-zinc-300'
                      }`}
                      title={
                        showGhostLaneGateway && systemGateway === 'vpn' && isAbsoluteExePath(appPath)
                          ? 'Click to cycle VPN, Direct Net & Ghost Lane (or drag wire to gateway)'
                          : 'Click card to toggle between VPN & Direct'
                      }
                    >
                      <div className="flex items-center space-x-2 min-w-0 flex-1 pr-1.5">
                        <div
                          className={`w-6 h-6 rounded-lg flex items-center justify-center shrink-0 border ${
                            isVpn
                              ? 'bg-white/10 border-white/20 text-white'
                              : isGhost
                                ? 'bg-emerald-500/15 border-emerald-400/30 text-emerald-300'
                                : 'bg-white/5 border-white/10 text-zinc-400'
                          }`}
                        >
                          <AppVisualIcon iconType={visual.iconType} className="w-3 h-3" />
                        </div>

                        <div className="min-w-0 flex-1">
                          <div className="text-[10px] font-semibold text-white truncate" title={visual.name}>
                            {visual.name}
                          </div>
                          <div className="text-[8px] text-zinc-400 truncate font-mono" title={appPath}>
                            {baseName}
                          </div>
                        </div>
                      </div>

                      <div className="flex items-center space-x-1 shrink-0">
                        <span
                          className={`text-[7.5px] font-mono px-1 py-0.5 rounded font-bold uppercase border ${
                            isVpn
                              ? 'bg-white text-black border-white'
                              : isGhost
                                ? 'bg-emerald-500/15 text-emerald-300 border-emerald-400/35'
                                : 'bg-white/10 text-zinc-400 border-white/10'
                          }`}
                        >
                          {isVpn ? 'VPN' : isGhost ? 'GHOST' : 'DIRECT'}
                        </span>

                        <button
                          type="button"
                          onMouseDown={(e) => e.stopPropagation()}
                          onClick={(e) => {
                            e.stopPropagation();
                            void handleRemoveApp(appPath);
                          }}
                          className="w-5 h-5 rounded-md flex items-center justify-center text-zinc-500 hover:text-white hover:bg-rose-500/20 cursor-pointer"
                          title="Remove application rule"
                        >
                          <Trash2 className="w-2.5 h-2.5" />
                        </button>
                      </div>

                      <div
                        ref={(el) => {
                          if (el) appDotRefs.current.set(appPath, el);
                          else appDotRefs.current.delete(appPath);
                        }}
                        className={`absolute -right-1.5 top-1/2 -translate-y-1/2 z-10 w-3 h-3 rounded-full border-2 border-[#0b0c10] shadow-md ${
                          isVpn
                            ? 'bg-white ring-2 ring-white/50'
                            : isGhost
                              ? 'bg-emerald-400 ring-2 ring-emerald-400/40'
                              : 'bg-zinc-500 ring-2 ring-white/20'
                        }`}
                      />
                    </div>
                  );
                })
              )}
            </div>
          </div>

          {/* Center Spacer for Bezier Wires */}
          <div className="flex-1 pointer-events-none" />

          {/* Right Column: Fixed Gateways (2 or 3 when Ghost Lane is enabled) */}
          <div
            className={`w-[94px] md:w-[126px] h-full flex flex-col pr-2 md:pr-3 z-10 shrink-0 ${
              showGhostLaneGateway ? 'justify-evenly py-2 gap-1.5' : 'justify-around py-5'
            }`}
          >
            <div
              onClick={() => handleConnectToGateway('vpn')}
              onMouseUp={() => handleConnectToGateway('vpn')}
              className={`${
                showGhostLaneGateway ? 'p-1.5 md:p-2' : 'p-2'
              } rounded-2xl border cursor-pointer relative bg-white/[0.07] hover:bg-white/[0.12] border-white/25 hover:border-white/45 shadow-[0_0_20px_rgba(255,255,255,0.08)] flex flex-col items-center text-center space-y-1 group will-change-transform transition-transform duration-150 active:scale-[0.98]`}
              title="Click to route selected traffic to VPN Tunnel"
            >
              <div
                ref={vpnDotRef}
                className="absolute -left-1.5 top-1/2 -translate-y-1/2 w-3 h-8 rounded-full border-2 border-[#0b0c10] bg-white ring-2 ring-white/50 shadow-md group-hover:scale-110"
              />
              <div className="w-7 h-7 rounded-xl bg-white/15 border border-white/30 text-white flex items-center justify-center shadow-inner">
                <Zap className="w-3.5 h-3.5" />
              </div>
              <div>
                <div className="text-[10.5px] font-bold text-white tracking-tight">VPN Tunnel</div>
                <div className="text-[8px] text-zinc-400 font-medium">Encrypted</div>
              </div>
            </div>

            <div
              onClick={() => handleConnectToGateway('direct')}
              onMouseUp={() => handleConnectToGateway('direct')}
              className={`${
                showGhostLaneGateway ? 'p-1.5 md:p-2' : 'p-2'
              } rounded-2xl border cursor-pointer relative bg-white/[0.03] hover:bg-white/[0.07] border-white/10 hover:border-white/25 shadow-sm flex flex-col items-center text-center space-y-1 group will-change-transform transition-transform duration-150 active:scale-[0.98]`}
              title="Click to route selected traffic directly to Internet (Userspace)"
            >
              <div
                ref={directDotRef}
                className="absolute -left-1.5 top-1/2 -translate-y-1/2 w-3 h-8 rounded-full border-2 border-[#0b0c10] bg-zinc-500 ring-2 ring-white/20 shadow-md group-hover:scale-110"
              />
              <div className="w-7 h-7 rounded-xl bg-white/5 border border-white/10 text-zinc-400 flex items-center justify-center shadow-inner">
                <Globe className="w-3.5 h-3.5" />
              </div>
              <div>
                <div className="text-[10.5px] font-bold text-zinc-300 tracking-tight">Direct Net</div>
                <div className="text-[8px] text-zinc-500 font-medium">Bypass ISP</div>
              </div>
            </div>

            {showGhostLaneGateway && (
              <div
                onClick={() => handleConnectToGateway('ghost_lane')}
                onMouseUp={() => handleConnectToGateway('ghost_lane')}
                className={`p-1.5 md:p-2 rounded-2xl border cursor-pointer relative bg-emerald-500/[0.07] hover:bg-emerald-500/[0.13] border-emerald-400/25 hover:border-emerald-400/45 shadow-[0_0_18px_rgba(52,211,153,0.08)] flex flex-col items-center text-center space-y-1 group will-change-transform transition-transform duration-150 active:scale-[0.98] ${
                  systemGateway !== 'vpn' ? 'opacity-45' : ''
                }`}
                title={
                  systemGateway !== 'vpn'
                    ? 'Ghost Lane Direct requires My System to use VPN'
                    : 'Click to bypass selected .exe at kernel level via Ghost Lane'
                }
              >
                <div
                  ref={ghostLaneDotRef}
                  className="absolute -left-1.5 top-1/2 -translate-y-1/2 w-3 h-8 rounded-full border-2 border-[#0b0c10] bg-emerald-400 ring-2 ring-emerald-400/40 shadow-md group-hover:scale-110"
                />
                <div className="w-7 h-7 rounded-xl bg-emerald-500/15 border border-emerald-400/30 text-emerald-300 flex items-center justify-center shadow-inner">
                  <GhostLaneIcon className="w-3.5 h-3.5" />
                </div>
                <div>
                  <div className="text-[10.5px] font-bold text-emerald-200 tracking-tight">Ghost Lane</div>
                  <div className="text-[8px] text-emerald-300/70 font-medium">
                    {systemGateway !== 'vpn'
                      ? 'Needs VPN Sys'
                      : activeTunBackend === 'wintun'
                        ? 'Wintun Fallback'
                        : 'Kernel Direct'}
                  </div>
                </div>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Smart First-Time Ghost Lane Recommendation Modal */}
      {showGhostLanePromo &&
        typeof document !== 'undefined' &&
        createPortal(
          <div
            onClick={dismissGhostLanePromo}
            className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 backdrop-blur-md p-4 select-none"
          >
            <div
              onClick={(e) => e.stopPropagation()}
              className="modern-surface rounded-3xl w-full max-w-sm p-4 shadow-2xl border border-emerald-400/25 space-y-3"
            >
              <div className="flex items-start justify-between gap-2.5">
                <div className="flex items-center gap-2.5 min-w-0">
                  <div className="w-8 h-8 rounded-xl bg-emerald-500/15 border border-emerald-400/30 text-emerald-300 flex items-center justify-center shrink-0">
                    <GhostLaneIcon className="w-4 h-4" />
                  </div>
                  <div className="min-w-0">
                    <div className="text-xs font-bold text-white tracking-tight">
                      Ghost Lane Plugin Recommended
                    </div>
                    <div className="text-[10px] text-emerald-300/80">
                      Faster kernel bypass for your Direct apps
                    </div>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={dismissGhostLanePromo}
                  className="text-zinc-400 hover:text-white transition cursor-pointer shrink-0 p-1 rounded-lg hover:bg-white/10"
                  aria-label="Close"
                >
                  <X className="w-4 h-4" />
                </button>
              </div>

              <p className="text-[11px] text-zinc-300 leading-relaxed">
                You have apps routed to <span className="text-white font-semibold">Direct Net</span> while
                Windows traffic goes through VPN. Installing the <span className="text-emerald-300 font-semibold">Ghost Lane</span> kernel driver gives you:
              </p>

              <div className="rounded-2xl bg-[#121317] border border-white/10 p-2.5 space-y-2 text-[10.5px]">
                <div className="flex items-start gap-2">
                  <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 mt-1.5 shrink-0" />
                  <p className="text-zinc-300 leading-snug">
                    <strong className="text-white">Kernel-Level Bypass:</strong> Excluded <code className="font-mono text-emerald-300">.exe</code> apps bypass VPN directly in the Windows kernel without Wintun userspace overhead.
                  </p>
                </div>
                <div className="flex items-start gap-2">
                  <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 mt-1.5 shrink-0" />
                  <p className="text-zinc-300 leading-snug">
                    <strong className="text-white">Lower Latency & Stability:</strong> Ideal for games, Discord, and local apps with zero extra packet copying.
                  </p>
                </div>
                <div className="flex items-start gap-2">
                  <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 mt-1.5 shrink-0" />
                  <p className="text-zinc-300 leading-snug">
                    <strong className="text-white">Live 3-Way Routing:</strong> Unlocks the <strong className="text-emerald-300">Ghost Lane</strong> gateway box right here for drag-and-drop hot-reload.
                  </p>
                </div>
              </div>

              <div className="flex items-center justify-end gap-2 pt-1">
                <button
                  type="button"
                  onClick={dismissGhostLanePromo}
                  className="px-3 py-1.5 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] border border-white/10 text-zinc-300 hover:text-white text-[11px] font-medium cursor-pointer transition-colors"
                >
                  Maybe Later
                </button>
                <button
                  type="button"
                  onClick={() => {
                    dismissGhostLanePromo();
                    onOpenPlugins?.();
                  }}
                  className="px-3.5 py-1.5 rounded-xl bg-emerald-400 hover:bg-emerald-300 text-black text-[11px] font-semibold cursor-pointer transition-colors inline-flex items-center gap-1 shadow-sm"
                >
                  <span>Open Plugins</span>
                  <ChevronRight className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          </div>,
          document.body
        )}
    </div>
  );
});

SplitTab.displayName = 'SplitTab';
