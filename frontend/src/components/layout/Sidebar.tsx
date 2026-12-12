import React, { useCallback, useEffect, useMemo, useRef } from 'react';
import { AppLogo, Github } from '../../icons';
import { NAV_TABS } from '../../constants/presets';
import type { AppTab } from '../../types';
import { openExternalUrl, startWindowDrag, WAILS_DRAG_STYLE } from '../../utils/platform';

interface SidebarProps {
  selectedTab: AppTab;
  setSelectedTab: (tab: AppTab) => void;
  connected: boolean;
  isWide?: boolean;
  appVersion?: string;
}

const TAB_STEP_PX = 42; // h-9 (36px) + gap-1.5 (6px)

/**
 * Left sidebar dock rail navigation.
 * Shows compact icon rail in 420px mode and smoothly expands into a labeled navigation sidebar in Landscape mode.
 */
export const Sidebar: React.FC<SidebarProps> = React.memo(({
  selectedTab,
  setSelectedTab,
  connected,
  isWide = false,
  appVersion,
}) => {
  const cleanVersion = appVersion ? appVersion.replace(/^v/i, '') : '';
  const hoverPillRef = useRef<HTMLDivElement>(null);
  const tooltipPosRef = useRef<HTMLDivElement>(null);
  const tooltipBoxRef = useRef<HTMLDivElement>(null);
  const tooltipLabelRef = useRef<HTMLSpanElement>(null);

  const activeIndex = useMemo(() => {
    const idx = NAV_TABS.findIndex((t) => t.id === selectedTab);
    return idx >= 0 ? idx : 0;
  }, [selectedTab]);

  const hideFloatingTooltip = useCallback(() => {
    if (tooltipBoxRef.current) {
      tooltipBoxRef.current.style.opacity = '0';
      tooltipBoxRef.current.style.transform = 'translate3d(-6px, 0, 0) scale(0.95)';
    }
  }, []);

  useEffect(() => {
    if (isWide) {
      hideFloatingTooltip();
    }
  }, [isWide, hideFloatingTooltip]);

  const handleDockLeave = useCallback(() => {
    if (hoverPillRef.current) {
      hoverPillRef.current.style.opacity = '0';
    }
    hideFloatingTooltip();
  }, [hideFloatingTooltip]);

  const handleTabHover = useCallback((idx: number) => {
    const pill = hoverPillRef.current;
    if (pill) {
      if (idx === activeIndex) {
        pill.style.opacity = '0';
      } else {
        pill.style.transform = `translate3d(0, ${idx * TAB_STEP_PX}px, 0)`;
        pill.style.opacity = '1';
      }
    }

    if (isWide) {
      hideFloatingTooltip();
      return;
    }

    const tab = NAV_TABS[idx];
    if (tab && tooltipPosRef.current && tooltipBoxRef.current) {
      if (tooltipLabelRef.current) tooltipLabelRef.current.textContent = tab.label;
      tooltipPosRef.current.style.transform = `translate3d(0, ${idx * TAB_STEP_PX}px, 0)`;
      tooltipBoxRef.current.style.opacity = '1';
      tooltipBoxRef.current.style.transform = 'translate3d(0, 0, 0) scale(1)';
    }
  }, [activeIndex, isWide, hideFloatingTooltip]);

  const handleTabSelect = useCallback((tabId: AppTab) => {
    if (hoverPillRef.current) {
      hoverPillRef.current.style.opacity = '0';
    }
    setSelectedTab(tabId);
  }, [setSelectedTab]);

  const handleOpenGithub = useCallback(() => {
    openExternalUrl('https://github.com/devlsam');
  }, []);

  return (
    <aside
      className={`h-full shrink-0 bg-[#08080A] flex flex-col py-2.5 justify-between z-30 select-none relative group/sidebar overflow-visible transition-[width,border-color] duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] ${
        isWide ? 'w-[184px] border-r border-white/[0.06]' : 'w-[66px] border-r border-transparent'
      }`}
    >
      <div className="flex flex-col space-y-4 w-full">
        {/* Top Brand Logo + Animated Wordmark in Landscape */}
        <div
          onMouseDown={(e) => startWindowDrag(e)}
          style={WAILS_DRAG_STYLE}
          className="h-10 w-full px-[15px] flex items-center shrink-0 wails-drag cursor-default"
        >
          <div className="w-9 h-9 shrink-0 flex items-center justify-center">
            <div className="relative flex items-center justify-center">
              <AppLogo className="w-7 h-7 text-white will-change-transform transition-transform duration-200 drop-shadow-[0_0_6px_rgba(255,255,255,0.42)] hover:scale-105" />
              {connected && (
                <span className="absolute -top-0.5 -right-0.5 w-2 h-2 rounded-full bg-white shadow-[0_0_6px_rgba(255,255,255,0.9)]" />
              )}
            </div>
          </div>

          <div
            className={`flex-1 pl-1 min-w-0 flex flex-col justify-center overflow-hidden whitespace-nowrap transition-[opacity,transform] ${
              isWide
                ? 'opacity-100 translate-x-0 duration-200 delay-75'
                : 'opacity-0 -translate-x-2 duration-100 pointer-events-none'
            }`}
          >
            <span className="text-[13px] font-extrabold tracking-tight text-white leading-none">
              BYP
            </span>
            <div className="flex items-center gap-1.5 mt-0.5 leading-none">
              <span className="text-[9px] font-mono uppercase tracking-wider text-zinc-400">
                {connected ? 'CONNECTED' : 'CLIENT'}
              </span>
              {cleanVersion && (
                <span className="text-[9px] font-mono text-zinc-500">v{cleanVersion}</span>
              )}
            </div>
          </div>
        </div>

        {/* Dock Navigation: 7 Tabs with Fixed Icon Anchors & Smooth Label Reveal */}
        <div onMouseLeave={handleDockLeave} className="w-full px-[15px]">
          <div className="flex flex-col gap-1.5 relative w-full">
            {/* Single GPU-gliding hover glow pill */}
            <div
              ref={hoverPillRef}
              aria-hidden="true"
              className="sidebar-hover-pill pointer-events-none absolute top-0 left-0 right-0 h-9 rounded-xl bg-white/[0.08] border border-white/10 opacity-0"
              style={{ transform: `translate3d(0, ${activeIndex * TAB_STEP_PX}px, 0)` }}
            />

            {/* Single GPU-gliding spring active pill */}
            <div
              aria-hidden="true"
              className="sidebar-spring-pill pointer-events-none absolute top-0 left-0 right-0 h-9 rounded-xl bg-white/20 border border-white/40 shadow-[0_2px_14px_rgba(255,255,255,0.22)]"
              style={{ transform: `translate3d(0, ${activeIndex * TAB_STEP_PX}px, 0)` }}
            />

            {NAV_TABS.map((tab, idx) => {
              const Icon = tab.icon;
              const isActive = idx === activeIndex;

              return (
                <div
                  key={tab.id}
                  onMouseEnter={() => handleTabHover(idx)}
                  className="relative w-full flex items-center"
                >
                  <button
                    type="button"
                    onClick={() => handleTabSelect(tab.id as AppTab)}
                    className={`relative z-10 w-full h-9 rounded-xl flex items-center overflow-hidden will-change-transform transition-transform duration-150 active:scale-[0.98] ${
                      isActive ? 'text-white' : 'text-zinc-400 hover:text-white'
                    }`}
                  >
                    {/* Fixed 36px Icon Box (stays anchored across width transition) */}
                    <div className="w-9 h-9 shrink-0 flex items-center justify-center pointer-events-none">
                      <Icon
                        className={`w-4 h-4 ${
                          isActive ? 'drop-shadow-[0_0_8px_rgba(255,255,255,0.85)]' : ''
                        }`}
                      />
                    </div>

                    {/* Smoothly Revealed Label */}
                    <div
                      className={`flex-1 pl-1 min-w-0 pr-2.5 flex items-center whitespace-nowrap transition-[opacity,transform] ${
                        isWide
                          ? 'opacity-100 translate-x-0 duration-200 delay-75'
                          : 'opacity-0 -translate-x-2 duration-100 pointer-events-none'
                      }`}
                    >
                      <span
                        className={`text-[11.5px] tracking-tight truncate ${
                          isActive ? 'font-semibold text-white' : 'font-medium'
                        }`}
                      >
                        {tab.shortLabel}
                      </span>
                    </div>
                  </button>
                </div>
              );
            })}

            {/* Floating Hover Tooltip (only active in Compact mode) */}
            <div
              ref={tooltipPosRef}
              aria-hidden="true"
              className="sidebar-hover-pill pointer-events-none absolute top-0 left-[50px] h-9 z-50 flex items-center"
              style={{ transform: `translate3d(0, ${activeIndex * TAB_STEP_PX}px, 0)` }}
            >
              <div
                ref={tooltipBoxRef}
                className="sidebar-tooltip flex items-center whitespace-nowrap px-2.5 py-1.5 rounded-lg bg-[#181920] border border-white/15 text-[10px] font-medium text-white shadow-[0_10px_28px_rgba(0,0,0,0.65)] opacity-0"
                style={{ transform: 'translate3d(-6px, 0, 0) scale(0.95)' }}
              >
                <span ref={tooltipLabelRef} />
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* Sidebar Bottom: GitHub Profile Link */}
      <div className="w-full px-[15px] mb-1">
        <div className="relative flex items-center group/gh">
          <button
            type="button"
            onClick={handleOpenGithub}
            className="w-full h-8 rounded-xl flex items-center overflow-hidden text-zinc-400 hover:text-white hover:bg-white/[0.08] hover:border-white/15 border border-transparent will-change-transform transition-[transform,background-color,border-color,color] duration-150 active:scale-[0.98]"
            title="GitHub Profile (@devlsam)"
          >
            <div className="w-9 h-8 shrink-0 flex items-center justify-center pointer-events-none">
              <Github className="w-4 h-4" />
            </div>
            <div
              className={`flex-1 pl-1 min-w-0 pr-2.5 flex items-center justify-between gap-1 whitespace-nowrap transition-[opacity,transform] ${
                isWide
                  ? 'opacity-100 translate-x-0 duration-200 delay-75'
                  : 'opacity-0 -translate-x-2 duration-100 pointer-events-none'
              }`}
            >
              <span className="text-[11px] font-medium truncate">GitHub</span>
              <span className="text-[9px] font-mono text-zinc-500 truncate">@devlsam</span>
            </div>
          </button>

          {!isWide && (
            <div className="sidebar-tooltip absolute left-[50px] z-50 pointer-events-none whitespace-nowrap px-2.5 py-1.5 rounded-lg bg-[#181920] border border-white/15 text-[10px] font-medium text-white shadow-[0_10px_28px_rgba(0,0,0,0.65)] flex items-center space-x-1.5 opacity-0 -translate-x-2 scale-95 group-hover/gh:opacity-100 group-hover/gh:translate-x-0 group-hover/gh:scale-100">
              <span>GitHub</span>
              <span className="text-[9px] font-mono text-zinc-400">@devlsam</span>
            </div>
          )}
        </div>
      </div>
    </aside>
  );
});

Sidebar.displayName = 'Sidebar';
