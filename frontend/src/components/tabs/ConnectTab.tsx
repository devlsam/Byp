import React, { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import { Lottie, type LottieHandle } from 'lottie-react';
import connectLottie from '../../assets/connect_lottie.json';

const LOTTIE_RENDERER_SETTINGS = {
  clearCanvas: true,
  dpr: typeof window !== 'undefined' ? Math.max(window.devicePixelRatio || 1, 2) : 2,
};

function truncateConfigName(name: string, maxChars = 18): string {
  const chars = Array.from(name);
  if (chars.length <= maxChars) {
    return name;
  }
  return `${chars.slice(0, maxChars).join('').trimEnd()}...`;
}

function seekAbsoluteRestingFrame(handle: LottieHandle, frame: 0 | 50) {
  const item = handle.animationItem;
  if (item) {
    // Always reset segment bounds before seeking so frame indices are absolute across [0..100]
    item.resetSegments(true);
    item.setDirection(1);
    item.goToAndStop(frame, true);
    return;
  }
  handle.setDirection('forward');
  handle.resetSegments();
  handle.seek(frame);
  handle.pause();
}

function transitionLottieToState(handle: LottieHandle, nextConnected: boolean) {
  const item = handle.animationItem;
  if (!item) {
    handle.playSegments(nextConnected ? [0, 50] : [60, 100], { queue: false });
    return;
  }

  const rawPos = item.isSubframeEnabled ? item.currentRawFrame : item.currentFrame;
  const absFrame = item.firstFrame + rawPos;

  if (nextConnected) {
    if (absFrame <= 1 || absFrame >= 98.5) {
      handle.playSegments([0, 50], { queue: false });
      return;
    }
    if (absFrame >= 49 && absFrame <= 60.9) {
      seekAbsoluteRestingFrame(handle, 50);
      return;
    }
    if (absFrame > 60.9 && absFrame < 98.5) {
      // Reverse smoothly from mid-disconnect right back into steady locked frame 60
      const start = Math.max(61, Math.min(99, Math.round(absFrame)));
      handle.playSegments([start, 60], { queue: false });
      return;
    }
    const start = Math.max(0, Math.min(49, Math.round(absFrame)));
    handle.playSegments([start, 50], { queue: false });
    return;
  }

  if (absFrame >= 39.5 && absFrame <= 60.5) {
    handle.playSegments([60, 100], { queue: false });
    return;
  }
  if (absFrame > 60.5 && absFrame < 99) {
    const start = Math.max(60, Math.min(99, Math.round(absFrame)));
    handle.playSegments([start, 100], { queue: false });
    return;
  }
  if (absFrame >= 1.5 && absFrame < 39.5) {
    // Reverse smoothly from mid-connect windup back to idle 0 instead of snapping to frame 60
    const start = Math.max(2, Math.min(39, Math.round(absFrame)));
    handle.playSegments([start, 0], { queue: false });
    return;
  }
  seekAbsoluteRestingFrame(handle, 0);
}

/**
 * Aligns audio transient onset with connect_lottie.json (60 fps) keyframes:
 * - Connect [0..50]: frames 0-14 pull back, 14-26 whip shut, spark impact at frames 23-26 (~375ms).
 * - Disconnect [60..100]: seam breaks open around frames 65-70 (~95ms), blades slide out 70-100.
 */
function getLottieSoundDelayMs(handle: LottieHandle | null, nextConnected: boolean): number {
  const item = handle?.animationItem;
  if (!item) {
    return nextConnected ? 375 : 95;
  }

  const rawPos = item.isSubframeEnabled ? item.currentRawFrame : item.currentFrame;
  const absFrame = item.firstFrame + rawPos;

  if (nextConnected) {
    if (absFrame <= 1 || absFrame >= 98.5) {
      return 375;
    }
    if (absFrame >= 49 && absFrame <= 60.9) {
      return 0;
    }
    if (absFrame > 60.9 && absFrame < 98.5) {
      // Mid-disconnect reversal plays [start -> 60]; land impact just as blades snap shut at 60.
      return Math.max(0, Math.round(((absFrame - 60) / 60) * 750));
    }
    return Math.max(0, Math.round(((22.5 - absFrame) / 60) * 1000));
  }

  if (absFrame >= 39.5 && absFrame <= 60.5) {
    return 95;
  }
  if (absFrame > 60.5 && absFrame < 99) {
    return Math.max(0, Math.round(((65.7 - absFrame) / 60) * 1000));
  }
  return 0;
}
import { Shuffle, ChevronRight, ChevronDown, Wifi, RefreshCw, ZeltunIcon, Star } from '../../icons';
import { LiveTrafficStats } from '../common/LiveTrafficStats';
import { formatTimer } from '../../utils/formatters';
import { formatDisplayName } from '../../utils/profileParser';
import { AppService } from '../../../bindings/changeme';
import type { Profile } from '../../../bindings/changeme/internal/storage/models';
import type { UpstreamTestResult } from '../../../bindings/changeme/internal/tun/models';
import type { AppTab } from '../../types';

interface ConnectTabProps {
  connected: boolean;
  connectedAt?: number | null;
  isActive?: boolean;
  isWide?: boolean;
  mode: string;
  activeProfile?: Profile;
  profiles: Profile[];
  selectedProfileId: string;
  upstreamHost?: string;
  upstreamPort?: number;
  onToggleConnect: (soundDelayMs?: number) => void;
  onModeChange: (mode: string) => void;
  onSelectTab: (tab: AppTab) => void;
  onSelectProfile: (id: string) => void;
  onPing?: (id: string, e?: React.MouseEvent) => void;
  pingingMap?: Record<string, boolean>;
  connectionPing?: number | null;
  connectionPingHost?: string;
  pingingConnection?: boolean;
  onPingConnection?: () => void;
}

/**
 * Isolated timer component that computes elapsed seconds from connectedAt and
 * only ticks while the Connect tab is visible.
 */
const SessionTimer: React.FC<{
  connected: boolean;
  connectedAt?: number | null;
  isActive: boolean;
  timeOnly?: boolean;
}> = React.memo(({ connected, connectedAt, isActive, timeOnly = false }) => {
  const [seconds, setSeconds] = useState(() =>
    connected && connectedAt ? Math.max(0, Math.floor((Date.now() - connectedAt) / 1000)) : 0
  );

  useEffect(() => {
    if (!connected) {
      setSeconds(0);
      return;
    }

    const origin = connectedAt || Date.now();
    const syncElapsed = () => {
      setSeconds(Math.max(0, Math.floor((Date.now() - origin) / 1000)));
    };

    syncElapsed();
    if (!isActive) return;

    const timer = setInterval(syncElapsed, 1000);
    return () => clearInterval(timer);
  }, [connected, connectedAt, isActive]);

  if (!connected) return null;

  if (timeOnly) {
    return (
      <span className="font-mono text-zinc-400 text-[11px] font-medium tabular-nums">
        {formatTimer(seconds)}
      </span>
    );
  }

  return (
    <>
      <span className="w-2 h-2 rounded-full bg-white shadow-[0_0_8px_rgba(255,255,255,0.9)]" />
      <span className="font-semibold text-zinc-200 uppercase tracking-wider text-[11px]">
        CONNECTED
      </span>
      <span className="text-white/30">•</span>
      <span className="font-mono text-zinc-300 text-[11px] font-medium">
        {formatTimer(seconds)}
      </span>
    </>
  );
});

SessionTimer.displayName = 'SessionTimer';

/**
 * Connect and traffic monitoring dashboard tab.
 */
export const ConnectTab: React.FC<ConnectTabProps> = React.memo(({
  connected,
  connectedAt,
  isActive = true,
  isWide = false,
  mode,
  activeProfile,
  profiles,
  selectedProfileId,
  upstreamHost = '127.0.0.1',
  upstreamPort = 10808,
  onToggleConnect,
  onModeChange,
  onSelectTab,
  onSelectProfile,
  onPing,
  pingingMap,
  connectionPing = null,
  connectionPingHost = '',
  pingingConnection = false,
  onPingConnection,
}) => {
  const lottieRef = useRef<LottieHandle>(null);
  const isFirstMount = useRef(true);
  const isReadyRef = useRef(false);
  const connectedRef = useRef(connected);
  connectedRef.current = connected;
  const prevConnectedRef = useRef(connected);
  const pickerContainerRef = useRef<HTMLDivElement>(null);
  const [showQuickPicker, setShowQuickPicker] = useState(false);
  const [testingUpstream, setTestingUpstream] = useState(false);
  const [upstreamProbe, setUpstreamProbe] = useState<UpstreamTestResult | null>(null);

  const cleanUpstreamHost = upstreamHost?.trim() || '127.0.0.1';
  const cleanUpstreamPort = upstreamPort > 0 ? upstreamPort : 10808;

  useEffect(() => {
    setShowQuickPicker(false);
  }, [isWide]);

  useEffect(() => {
    if (!showQuickPicker || !isWide) return;
    const handlePointerDown = (e: PointerEvent) => {
      if (pickerContainerRef.current && !pickerContainerRef.current.contains(e.target as Node)) {
        setShowQuickPicker(false);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setShowQuickPicker(false);
    };
    window.addEventListener('pointerdown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('pointerdown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [showQuickPicker, isWide]);

  const orderedProfiles = useMemo(
    () => [...profiles.filter((p) => p.favorite), ...profiles.filter((p) => !p.favorite)],
    [profiles]
  );

  useEffect(() => {
    setUpstreamProbe(null);
  }, [cleanUpstreamHost, cleanUpstreamPort]);

  const handleTestUpstream = async (e: React.MouseEvent) => {
    e.stopPropagation();
    if (testingUpstream) return;
    setTestingUpstream(true);
    try {
      const res = await AppService.TestUpstreamProxy(cleanUpstreamHost, cleanUpstreamPort);
      setUpstreamProbe(res);
    } catch {
      setUpstreamProbe(null);
    } finally {
      setTestingUpstream(false);
    }
  };

  const handleHeroToggleClick = useCallback(() => {
    const delayMs = getLottieSoundDelayMs(lottieRef.current, !connectedRef.current);
    onToggleConnect(delayMs);
  }, [onToggleConnect]);

  const handleCycleMode = () => {
    const next =
      mode === 'tun'
        ? 'upstream'
        : mode === 'upstream'
        ? 'proxy'
        : 'tun';
    onModeChange(next);
  };

  const handleAnimationReady = useCallback(() => {
    isReadyRef.current = true;
    const handle = lottieRef.current;
    const latestConnected = connectedRef.current;
    if (handle) {
      if (isFirstMount.current || latestConnected === prevConnectedRef.current) {
        seekAbsoluteRestingFrame(handle, latestConnected ? 50 : 0);
      } else {
        transitionLottieToState(handle, latestConnected);
      }
    }
    prevConnectedRef.current = latestConnected;
  }, []);

  const lottieSubscriptions = useMemo(
    () => ({ ready: handleAnimationReady }),
    [handleAnimationReady]
  );

  useEffect(() => {
    if (isFirstMount.current) {
      isFirstMount.current = false;
      prevConnectedRef.current = connected;
      return;
    }

    if (!isReadyRef.current || !lottieRef.current) return;

    if (connected !== prevConnectedRef.current) {
      prevConnectedRef.current = connected;
      transitionLottieToState(lottieRef.current, connected);
    }
  }, [connected]);

  const activeFullName = activeProfile
    ? formatDisplayName(activeProfile.name) || activeProfile.server
    : 'Choose a Config';

  const renderQuickPickerRows = (emptyMessage: string) =>
    orderedProfiles.length === 0 ? (
      <div className="text-xs text-zinc-400 font-medium p-3 text-center">{emptyMessage}</div>
    ) : (
      orderedProfiles.map((p) => {
        const displayName = formatDisplayName(p.name) || p.server;
        const isSelected = selectedProfileId === p.id;
        return (
          <div
            key={p.id}
            onClick={() => {
              onSelectProfile(p.id);
              setShowQuickPicker(false);
            }}
            className={`contain-row p-2.5 rounded-xl flex items-center justify-between gap-2 text-xs cursor-pointer font-medium transition-colors ${
              isSelected
                ? 'bg-white/[0.14] border border-white/20 text-white font-semibold shadow-sm'
                : 'border border-transparent hover:bg-white/[0.08] text-white/80'
            }`}
          >
            <div className="flex items-center gap-1.5 min-w-0 flex-1">
              <span
                className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                  isSelected
                    ? connected
                      ? 'bg-white shadow-[0_0_6px_rgba(255,255,255,0.9)]'
                      : 'bg-white'
                    : 'bg-white/20'
                }`}
              />
              {p.favorite && <Star className="w-2.5 h-2.5 text-amber-300 shrink-0" />}
              <span className="truncate min-w-0" title={displayName} dir="auto">
                {displayName}
              </span>
              <span className="text-[9px] font-mono uppercase opacity-75 font-semibold whitespace-nowrap shrink-0">
                {p.protocol}
              </span>
            </div>
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onPing?.(p.id, e);
              }}
              disabled={pingingMap?.[p.id]}
              title="Test ping"
              className={`text-[9px] font-mono px-2 py-0.5 rounded-lg border shrink-0 cursor-pointer ${
                pingingMap?.[p.id]
                  ? 'bg-white/20 text-white border-white/30'
                  : p.ping > 0
                  ? 'bg-white/10 text-zinc-200 border-white/15 hover:bg-white/20 hover:text-white'
                  : 'bg-white/5 text-zinc-400 border-white/10 hover:text-white'
              }`}
            >
              {pingingMap?.[p.id] ? '...' : p.ping > 0 ? `${p.ping}ms` : 'Ping'}
            </button>
          </div>
        );
      })
    );

  const wideModeSlot = (
    <button
      type="button"
      onClick={handleCycleMode}
      title="Click to switch mode (TUN / UPSTREAM / PROXY)"
      className="px-4 py-2.5 flex flex-col justify-center text-left hover:bg-white/[0.04] transition-colors cursor-pointer group min-w-0"
    >
      <div className="flex items-center justify-between gap-1.5 text-zinc-400 w-full">
        <div className="flex items-center gap-1.5 min-w-0">
          {mode === 'tun' || mode === 'upstream' ? (
            <ZeltunIcon className="w-3 h-3 text-white shrink-0" />
          ) : (
            <Shuffle className="w-3 h-3 text-white shrink-0" />
          )}
          <span className="text-[9.5px] font-semibold uppercase tracking-wider truncate">
            MODE
          </span>
        </div>
        <RefreshCw className="w-2.5 h-2.5 text-zinc-500 opacity-0 group-hover:opacity-100 transition-opacity shrink-0" />
      </div>
      <div className="mt-1 flex items-baseline gap-1.5 min-w-0">
        <span className="text-[13px] font-bold font-mono text-white uppercase tracking-tight truncate">
          {mode.toUpperCase()}
        </span>
      </div>
    </button>
  );

  return (
    <div
      className={`flex-1 flex flex-col overflow-y-auto ${
        isWide ? 'px-5 pt-2.5 pb-4 justify-between md:overflow-hidden' : 'p-5 space-y-5'
      }`}
    >
      {/* 1. TOP BAR: Compact Dashboard Header OR Wide Minimal Config Pill Dropdown */}
      {isWide ? (
        <div ref={pickerContainerRef} className="relative z-30 shrink-0 w-full">
          {mode === 'upstream' ? (
            <div
              onClick={() => onSelectTab('socks')}
              className="modern-surface-interactive rounded-2xl px-4 py-2.5 flex items-center justify-between gap-3 cursor-pointer group"
            >
              <div className="flex items-center gap-2.5 min-w-0 flex-1">
                <span
                  className={`w-2 h-2 rounded-full shrink-0 ${
                    connected
                      ? 'bg-white shadow-[0_0_6px_rgba(255,255,255,0.9)]'
                      : upstreamProbe?.socksReady
                      ? 'bg-emerald-400 shadow-[0_0_6px_rgba(52,211,153,0.7)]'
                      : 'bg-white/40'
                  }`}
                />
                <span className="text-xs font-semibold text-white truncate">Upstream Proxy</span>
                <span className="text-[9px] font-mono uppercase px-1.5 py-0.5 rounded bg-white/10 text-zinc-200 font-semibold border border-white/10 shrink-0">
                  SOCKS5
                </span>
                <span className="text-[11px] text-zinc-400 font-mono truncate">
                  socks5://{cleanUpstreamHost}:{cleanUpstreamPort}
                </span>
              </div>

              <div className="flex items-center gap-2 shrink-0">
                <button
                  type="button"
                  onClick={handleTestUpstream}
                  disabled={testingUpstream}
                  title={upstreamProbe?.message || 'Test external SOCKS5 proxy availability'}
                  className={`text-[10px] font-mono font-medium px-2.5 py-1 rounded-lg border cursor-pointer ${
                    testingUpstream
                      ? 'bg-white/20 text-white border-white/30'
                      : upstreamProbe?.socksReady
                      ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30 hover:bg-emerald-500/25'
                      : upstreamProbe && !upstreamProbe.socksReady
                      ? 'bg-rose-500/15 text-rose-300 border-rose-500/30 hover:bg-rose-500/25'
                      : 'bg-white/5 text-zinc-400 border-white/10 hover:text-white hover:bg-white/10'
                  }`}
                >
                  {testingUpstream
                    ? '...'
                    : upstreamProbe?.socksReady
                    ? `${upstreamProbe.latencyMs}ms`
                    : upstreamProbe
                    ? 'ERR'
                    : 'Test'}
                </button>
                <span className="text-[11px] font-medium text-zinc-300 group-hover:text-white flex items-center gap-0.5">
                  <span>Configure</span>
                  <ChevronRight className="w-3 h-3" />
                </span>
              </div>
            </div>
          ) : (
            <>
              <button
                type="button"
                aria-expanded={showQuickPicker}
                onClick={() => setShowQuickPicker((prev) => !prev)}
                className="w-full modern-surface-interactive rounded-2xl px-4 py-2.5 flex items-center justify-between gap-3 cursor-pointer text-left"
              >
                <div className="flex items-center gap-2.5 min-w-0 flex-1">
                  <span
                    className={`w-2 h-2 rounded-full shrink-0 ${
                      connected ? 'bg-white shadow-[0_0_6px_rgba(255,255,255,0.9)]' : 'bg-white/40'
                    }`}
                  />
                  {activeProfile?.favorite && (
                    <Star className="w-3 h-3 text-amber-300 shrink-0" />
                  )}
                  <span
                    className="text-xs font-semibold text-white truncate min-w-0"
                    title={activeProfile ? activeFullName : undefined}
                    dir="auto"
                  >
                    {activeProfile ? truncateConfigName(activeFullName, 30) : activeFullName}
                  </span>
                  {activeProfile && (
                    <span className="text-[10.5px] text-zinc-500 font-mono truncate">
                      {activeProfile.server}:{activeProfile.port}
                    </span>
                  )}
                </div>

                <div className="flex items-center gap-2 shrink-0">
                  {activeProfile && (
                    <span className="text-[9.5px] font-mono uppercase px-2 py-0.5 rounded-md bg-white/[0.08] text-zinc-200 font-semibold border border-white/10 whitespace-nowrap">
                      {activeProfile.protocol}
                    </span>
                  )}
                  <ChevronDown
                    className={`w-3.5 h-3.5 text-zinc-400 transition-transform duration-150 ${
                      showQuickPicker ? 'rotate-180 text-white' : ''
                    }`}
                  />
                </div>
              </button>

              {showQuickPicker && (
                <div className="absolute inset-x-0 top-full mt-2 z-40 rounded-2xl bg-[#14161c]/98 border border-white/15 shadow-[0_24px_64px_rgba(0,0,0,0.85)] overflow-hidden">
                  <div className="px-3.5 py-2 border-b border-white/[0.08] flex items-center justify-between bg-[#101218]">
                    <span className="text-[10px] font-semibold uppercase tracking-wider text-zinc-400">
                      Select Config ({orderedProfiles.length})
                    </span>
                    <button
                      type="button"
                      onClick={() => {
                        setShowQuickPicker(false);
                        onSelectTab('configs');
                      }}
                      className="text-[11px] font-medium text-zinc-300 hover:text-white flex items-center gap-0.5 cursor-pointer"
                    >
                      <span>All Nodes</span>
                      <ChevronRight className="w-3 h-3" />
                    </button>
                  </div>
                  <div className="p-2 space-y-1 max-h-[260px] overflow-y-auto">
                    {renderQuickPickerRows('No configs available.')}
                  </div>
                </div>
              )}
            </>
          )}
        </div>
      ) : (
        <div className="flex items-center justify-between shrink-0">
          <div>
            <h1 className="text-[15px] font-bold tracking-tight text-white leading-tight">
              Dashboard
            </h1>
            <p className="text-[11px] text-zinc-400 font-medium tracking-normal mt-0.5">
              {connected
                ? mode === 'upstream'
                  ? 'Upstream TUN Service Active'
                  : 'Encrypted Tunnel Active'
                : 'Ready to Connect'}
            </p>
          </div>

          {/* Mode Toggle Glass Pill */}
          <button
            onClick={handleCycleMode}
            title="Click to switch mode (TUN / UPSTREAM / PROXY)"
            className="text-[10px] font-mono font-semibold uppercase px-2.5 py-1 rounded-full bg-white/[0.06] hover:bg-white/[0.12] border border-white/10 text-zinc-200 hover:text-white flex items-center space-x-1 shadow-sm cursor-pointer"
          >
            {mode === 'tun' || mode === 'upstream' ? (
              <ZeltunIcon className="w-3 h-3 text-white shrink-0" />
            ) : (
              <Shuffle className="w-3 h-3 text-white shrink-0" />
            )}
            <span>{mode.toUpperCase()}</span>
          </button>
        </div>
      )}

      {/* 2. HERO CONNECT BUTTON SECTION (stable Lottie instance across Compact & Wide) */}
      <div
        className={
          isWide
            ? 'flex-1 min-h-0 flex flex-col items-center justify-center relative py-2'
            : 'flex flex-col items-center justify-center py-2'
        }
      >
        <button
          type="button"
          onClick={handleHeroToggleClick}
          aria-label={connected ? 'Disconnect from VPN' : 'Connect to VPN'}
          className="relative flex items-center justify-center p-0 bg-transparent border-0 outline-none cursor-pointer group focus:outline-none will-change-transform transition-transform duration-300 hover:scale-105 active:scale-95"
        >
          {/* Subtle Ambient Radial Glow behind the icon when connected (no blur filter cost) */}
          <div
            className={`absolute ${
              isWide ? 'w-40 h-40' : 'w-36 h-36'
            } rounded-full will-change-[opacity,transform] transition-[opacity,transform] duration-500 pointer-events-none -z-10 ${
              connected ? 'opacity-100 scale-110' : 'opacity-0 scale-90'
            }`}
            style={{
              contain: 'layout style paint',
              background:
                'radial-gradient(circle, rgba(255,255,255,0.14) 0%, rgba(255,255,255,0.03) 48%, transparent 72%)',
            }}
          />

          <Lottie
            lottieRef={lottieRef}
            src={connectLottie}
            renderer="canvas"
            rendererSettings={LOTTIE_RENDERER_SETTINGS}
            autoplay={false}
            loop={false}
            subscriptions={lottieSubscriptions}
            style={{ contain: 'layout style paint', willChange: 'transform, opacity' }}
            className={`${
              isWide ? 'w-44 h-44' : 'w-40 h-40'
            } select-none pointer-events-none transition-[opacity,width,height] duration-200 ${
              connected
                ? 'opacity-100 drop-shadow-[0_0_16px_rgba(255,255,255,0.5)]'
                : 'opacity-75 group-hover:opacity-100'
            }`}
          />
        </button>

        {/* Status, Latency & Session Duration underneath Hero button */}
        {isWide ? (
          <div className="mt-2.5 flex flex-col items-center space-y-1.5">
            <span
              className={`text-[15px] font-semibold tracking-tight ${
                connected ? 'text-white' : 'text-zinc-300'
              }`}
            >
              {connected ? 'Connected' : 'Disconnected'}
            </span>

            {connected && (
              <div className="flex items-center gap-2 text-xs">
                <button
                  type="button"
                  onClick={() => onPingConnection?.()}
                  disabled={pingingConnection}
                  title={`Live latency to ${connectionPingHost || 'gstatic.com'} (Google) — click to re-test`}
                  className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full bg-white/[0.04] hover:bg-white/[0.1] border border-white/[0.08] text-[11px] font-mono text-zinc-300 hover:text-white cursor-pointer transition-colors disabled:opacity-60"
                >
                  <Wifi className="w-3 h-3 text-zinc-300" />
                  <span>
                    {pingingConnection || connectionPing === null
                      ? '...'
                      : connectionPing > 0
                      ? `${connectionPing} ms`
                      : 'Timeout'}
                  </span>
                </button>
                <span className="text-white/25">•</span>
                <SessionTimer connected={connected} connectedAt={connectedAt} isActive={isActive} timeOnly />
              </div>
            )}
          </div>
        ) : (
          <div className="mt-3 h-5 flex items-center justify-center space-x-2 text-xs">
            {connected ? (
              <>
                <SessionTimer connected={connected} connectedAt={connectedAt} isActive={isActive} />
                <span className="text-white/30">•</span>
                <button
                  type="button"
                  onClick={() => onPingConnection?.()}
                  disabled={pingingConnection}
                  title={`Live latency to ${connectionPingHost || 'gstatic.com'} — click to re-test`}
                  className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-md bg-white/[0.05] hover:bg-white/[0.12] border border-white/10 text-[10px] font-mono text-zinc-200 hover:text-white cursor-pointer transition-colors disabled:opacity-60"
                >
                  <Wifi className="w-3 h-3" />
                  <span>
                    {pingingConnection || connectionPing === null
                      ? '...'
                      : connectionPing > 0
                      ? `${connectionPing}ms`
                      : 'Err'}
                  </span>
                </button>
              </>
            ) : (
              <>
                <span className="w-1.5 h-1.5 rounded-full bg-zinc-600" />
                <span className="font-semibold text-zinc-500 uppercase tracking-wider text-[11px]">
                  DISCONNECTED
                </span>
              </>
            )}
          </div>
        )}
      </div>

      {/* 3. COMPACT ACTIVE CONFIG OR UPSTREAM TARGET SELECTOR */}
      {!isWide &&
        (mode === 'upstream' ? (
          <div className="space-y-2">
            <div className="flex items-center justify-between text-[11px] font-semibold uppercase tracking-wider text-zinc-400 px-1">
              <span>Upstream Proxy Target</span>
              <button
                onClick={() => onSelectTab('socks')}
                className="text-zinc-300 hover:text-white text-[11px] font-medium flex items-center space-x-0.5 cursor-pointer"
              >
                <span>Configure</span>
                <ChevronRight className="w-3 h-3" />
              </button>
            </div>

            <div
              onClick={() => onSelectTab('socks')}
              className="modern-surface-interactive rounded-2xl p-3.5 flex items-center justify-between gap-2.5 cursor-pointer group"
            >
              <div className="flex items-center space-x-3 min-w-0 flex-1">
                <div
                  className={`w-2 h-2 rounded-full shrink-0 ${
                    connected
                      ? 'bg-white shadow-[0_0_6px_rgba(255,255,255,0.9)]'
                      : upstreamProbe?.socksReady
                      ? 'bg-emerald-400 shadow-[0_0_6px_rgba(52,211,153,0.7)]'
                      : 'bg-white/40'
                  }`}
                />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center space-x-1.5 min-w-0">
                    <span className="text-xs font-semibold text-white truncate">
                      Upstream Proxy
                    </span>
                    <span className="text-[9px] font-mono uppercase px-1.5 py-0.5 rounded bg-white/10 text-zinc-200 font-semibold border border-white/10 whitespace-nowrap shrink-0">
                      SOCKS5
                    </span>
                  </div>
                  <div className="text-[10px] text-zinc-400 font-mono font-normal truncate mt-0.5">
                    socks5://{cleanUpstreamHost}:{cleanUpstreamPort}
                  </div>
                </div>
              </div>

              <div className="flex items-center space-x-2 shrink-0">
                <button
                  type="button"
                  onClick={handleTestUpstream}
                  disabled={testingUpstream}
                  title={upstreamProbe?.message || 'Test external SOCKS5 proxy availability'}
                  className={`text-[10px] font-mono font-medium px-2 py-0.5 rounded-lg border cursor-pointer select-none will-change-transform transition-transform duration-150 ${
                    testingUpstream
                      ? 'bg-white/20 text-white border-white/30'
                      : upstreamProbe?.socksReady
                      ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30 hover:bg-emerald-500/25 active:scale-95'
                      : upstreamProbe && !upstreamProbe.socksReady
                      ? 'bg-rose-500/15 text-rose-300 border-rose-500/30 hover:bg-rose-500/25 active:scale-95'
                      : 'bg-white/5 text-zinc-400 border-white/10 hover:text-white hover:bg-white/10 active:scale-95'
                  }`}
                >
                  {testingUpstream
                    ? '...'
                    : upstreamProbe?.socksReady
                    ? `${upstreamProbe.latencyMs}ms`
                    : upstreamProbe
                    ? 'ERR'
                    : 'Test'}
                </button>
                <span className="text-[10px] px-2.5 py-1 rounded-xl bg-white/10 text-zinc-200 font-medium group-hover:bg-white/20 group-hover:text-white border border-white/10">
                  Edit
                </span>
              </div>
            </div>
          </div>
        ) : (
          <div className="space-y-2">
            <div className="flex items-center justify-between text-[11px] font-semibold uppercase tracking-wider text-zinc-400 px-1">
              <span>Selected Config</span>
              <button
                onClick={() => onSelectTab('configs')}
                className="text-zinc-300 hover:text-white text-[11px] font-medium flex items-center space-x-0.5"
              >
                <span>All Nodes</span>
                <ChevronRight className="w-3 h-3" />
              </button>
            </div>

            <div
              onClick={() => setShowQuickPicker((prev) => !prev)}
              className="modern-surface-interactive rounded-2xl p-3.5 flex items-center justify-between gap-2.5 cursor-pointer group"
            >
              <div className="flex items-center gap-2.5 min-w-0 flex-1">
                <div
                  className={`w-2 h-2 rounded-full shrink-0 ${
                    connected ? 'bg-white shadow-[0_0_6px_rgba(255,255,255,0.9)]' : 'bg-white/40'
                  }`}
                />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-1.5 min-w-0">
                    {activeProfile?.favorite && (
                      <Star className="w-3 h-3 text-amber-300 shrink-0" />
                    )}
                    <span
                      className="text-xs font-semibold text-white truncate min-w-0"
                      title={activeProfile ? activeFullName : undefined}
                      dir="auto"
                    >
                      {activeProfile ? truncateConfigName(activeFullName, 18) : activeFullName}
                    </span>
                  </div>
                  <div
                    className="text-[10px] text-zinc-400 font-mono font-normal truncate mt-0.5"
                    title={
                      activeProfile ? `${activeProfile.server}:${activeProfile.port}` : undefined
                    }
                  >
                    {activeProfile
                      ? `${activeProfile.server}:${activeProfile.port}`
                      : 'Click to select node'}
                  </div>
                </div>
              </div>

              {activeProfile && (
                <div className="flex items-center gap-1.5 shrink-0">
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      onPing?.(activeProfile.id, e);
                    }}
                    disabled={pingingMap?.[activeProfile.id]}
                    title="Click to test latency (Ping)"
                    className={`h-6 inline-flex items-center justify-center text-[10px] font-mono font-medium px-2 rounded-lg border whitespace-nowrap cursor-pointer select-none will-change-transform transition-transform duration-150 ${
                      pingingMap?.[activeProfile.id]
                        ? 'bg-white/20 text-white border-white/30'
                        : activeProfile.ping > 0
                        ? 'bg-white/10 text-zinc-200 border-white/15 hover:bg-white/20 hover:text-white hover:border-white/30 active:scale-95'
                        : 'bg-white/5 text-zinc-400 border-white/10 hover:text-white hover:bg-white/10 active:scale-95'
                    }`}
                  >
                    {pingingMap?.[activeProfile.id]
                      ? '...'
                      : activeProfile.ping > 0
                      ? `${activeProfile.ping}ms`
                      : 'Ping'}
                  </button>
                  <span className="h-6 inline-flex items-center justify-center text-[10px] font-mono uppercase px-2.5 rounded-lg bg-white/10 text-zinc-200 font-semibold border border-white/10 whitespace-nowrap shrink-0">
                    {activeProfile.protocol}
                  </span>
                </div>
              )}
            </div>

            {/* Quick Config Dropdown (Favorites first, preserving manual order) */}
            {showQuickPicker && (
              <div className="modern-surface rounded-2xl p-2 space-y-1 max-h-44 overflow-y-auto shadow-2xl">
                {renderQuickPickerRows('No configs available.')}
              </div>
            )}
          </div>
        ))}

      {/* 4. DATA USAGE & SPEED COUNTERS (cards in Compact, unified HUD dock in Wide) */}
      <LiveTrafficStats
        isActive={isActive}
        mode={mode}
        connected={connected}
        variant={isWide ? 'bar' : 'cards'}
        modeSlot={isWide ? wideModeSlot : undefined}
      />
    </div>
  );
});

ConnectTab.displayName = 'ConnectTab';
