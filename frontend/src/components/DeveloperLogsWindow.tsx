import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Events, Window } from '@wailsio/runtime';
import { AppService } from '../../bindings/changeme';
import type { LogEntry } from '../../bindings/changeme/models';
import { startWindowDrag, WAILS_DRAG_STYLE } from '../utils/platform';
import {
  ArrowDown,
  Check,
  Copy,
  Maximize2,
  Minus,
  Pause,
  Play,
  Search,
  Terminal,
  Trash2,
  X,
} from '../icons';

const MAX_DEV_LOGS = 1000;

type FilterTab = 'ALL' | 'ERROR' | 'WARN' | 'ZELTUN' | 'TUN' | 'XRAY' | 'PLUGIN' | 'APP';

const FILTER_TABS: FilterTab[] = ['ALL', 'ERROR', 'WARN', 'ZELTUN', 'TUN', 'XRAY', 'PLUGIN', 'APP'];

function sourceBadgeClass(source: string): string {
  switch (source) {
    case 'ZELTUN':
      return 'bg-white/15 text-white border-white/25';
    case 'TUN':
      return 'bg-zinc-700/60 text-zinc-100 border-white/15';
    case 'XRAY':
      return 'bg-zinc-800/90 text-zinc-200 border-white/15';
    case 'PLUGIN':
      return 'bg-white/10 text-zinc-200 border-white/20';
    case 'UPDATER':
      return 'bg-zinc-800/70 text-zinc-300 border-white/10';
    case 'NET':
      return 'bg-zinc-800/70 text-zinc-300 border-white/10';
    default:
      return 'bg-white/[0.06] text-zinc-400 border-white/10';
  }
}

/**
 * Dedicated resizable monochrome glass terminal window for real-time BYP developer logs.
 */
export const DeveloperLogsWindow: React.FC = () => {
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [filter, setFilter] = useState<FilterTab>('ALL');
  const [search, setSearch] = useState('');
  const [paused, setPaused] = useState(false);
  const [autoScroll, setAutoScroll] = useState(true);
  const [copied, setCopied] = useState(false);
  const viewportRef = useRef<HTMLDivElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const pausedRef = useRef(paused);

  useEffect(() => {
    pausedRef.current = paused;
  }, [paused]);

  useEffect(() => {
    let mounted = true;
    AppService.GetDeveloperLogs()
      .then((initial) => {
        if (mounted && Array.isArray(initial)) {
          setLogs(initial.slice(-MAX_DEV_LOGS));
        }
      })
      .catch(() => {});

    const unbindEntry = Events.On('devlog:entry', (ev: any) => {
      if (pausedRef.current || !ev?.data) return;
      const entry = ev.data as LogEntry;
      setLogs((prev) => {
        if (prev.length > 0 && prev[prev.length - 1].id === entry.id) {
          return prev;
        }
        const next = [...prev, entry];
        return next.length > MAX_DEV_LOGS ? next.slice(next.length - MAX_DEV_LOGS) : next;
      });
    });

    const unbindClear = Events.On('devlog:clear', () => {
      setLogs([]);
    });

    return () => {
      mounted = false;
      unbindEntry();
      unbindClear();
    };
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && search) {
        setSearch('');
      } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f') {
        e.preventDefault();
        searchInputRef.current?.focus();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [search]);

  const filteredLogs = useMemo(() => {
    const q = search.trim().toLowerCase();
    return logs.filter((entry) => {
      if (filter === 'ERROR' && entry.level !== 'error') return false;
      if (filter === 'WARN' && entry.level !== 'warn') return false;
      if (
        filter !== 'ALL' &&
        filter !== 'ERROR' &&
        filter !== 'WARN' &&
        entry.source !== filter
      ) {
        return false;
      }
      if (!q) return true;
      return (
        entry.message.toLowerCase().includes(q) ||
        entry.source.toLowerCase().includes(q) ||
        entry.level.toLowerCase().includes(q) ||
        entry.timestamp.toLowerCase().includes(q)
      );
    });
  }, [logs, filter, search]);

  const errorCount = useMemo(
    () => logs.reduce((acc, item) => acc + (item.level === 'error' ? 1 : 0), 0),
    [logs]
  );

  useEffect(() => {
    if (!autoScroll || paused) return;
    const el = viewportRef.current;
    if (el) {
      el.scrollTop = el.scrollHeight;
    }
  }, [filteredLogs, autoScroll, paused]);

  const handleViewportScroll = useCallback(() => {
    const el = viewportRef.current;
    if (!el) return;
    const distFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
    const nearBottom = distFromBottom < 28;
    setAutoScroll(nearBottom);
  }, []);

  const handleJumpLatest = useCallback(() => {
    setAutoScroll(true);
    if (viewportRef.current) {
      viewportRef.current.scrollTop = viewportRef.current.scrollHeight;
    }
  }, []);

  const handleCopy = useCallback(async () => {
    const text = filteredLogs
      .map(
        (l) =>
          `[${l.timestamp}] [${l.level.toUpperCase()}] [${l.source}] ${l.message}`
      )
      .join('\n');
    try {
      await navigator.clipboard?.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {
      // Ignore clipboard failures in restricted contexts.
    }
  }, [filteredLogs]);

  const handleClear = useCallback(() => {
    void AppService.ClearDeveloperLogs().catch(() => {});
    setLogs([]);
  }, []);

  return (
    <div className="h-screen w-screen bg-[#0d0e12] text-zinc-100 flex flex-col overflow-hidden select-none border border-white/10">
      {/* Subtle monochrome top ambient glow */}
      <div
        className="pointer-events-none fixed inset-x-0 top-0 h-40 -z-0"
        style={{
          background:
            'radial-gradient(ellipse 70% 100% at 50% 0%, rgba(255,255,255,0.055), transparent 75%)',
        }}
      />

      {/* Frameless Draggable Header */}
      <header
        onMouseDown={(e) => startWindowDrag(e, 'button, input, .wails-no-drag')}
        style={WAILS_DRAG_STYLE}
        className="relative z-10 h-11 shrink-0 bg-[#111216]/95 backdrop-blur-xl border-b border-white/10 flex items-center justify-between px-3.5 wails-drag cursor-default"
      >
        <div className="flex items-center gap-2.5 min-w-0">
          <div className="w-7 h-7 rounded-xl bg-white/[0.08] border border-white/15 flex items-center justify-center shrink-0">
            <Terminal className="w-3.5 h-3.5 text-white" />
          </div>
          <div className="flex items-center gap-2 min-w-0">
            <span className="text-xs font-semibold text-white tracking-tight truncate">
              Developer Logs
            </span>
            <span
              className={`inline-flex items-center gap-1.5 text-[9px] font-mono font-semibold px-2 py-0.5 rounded-full border ${
                paused
                  ? 'bg-amber-500/15 text-amber-300 border-amber-500/30'
                  : 'bg-white/10 text-white border-white/20'
              }`}
            >
              <span
                className={`w-1.5 h-1.5 rounded-full ${
                  paused
                    ? 'bg-amber-300'
                    : 'bg-white shadow-[0_0_8px_rgba(255,255,255,0.95)] animate-pulse'
                }`}
              />
              {paused ? 'PAUSED' : 'LIVE'}
            </span>
            <span className="text-[10px] font-mono text-zinc-500 hidden sm:inline">
              {filteredLogs.length} / {logs.length}
            </span>
          </div>
        </div>

        <div className="flex items-center gap-1 wails-no-drag pointer-events-auto">
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              Window.Minimise();
            }}
            title="Minimize"
            className="w-7 h-7 rounded-lg flex items-center justify-center text-zinc-400 hover:text-white hover:bg-white/10 cursor-pointer transition-colors"
          >
            <Minus className="w-3.5 h-3.5" />
          </button>
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              Window.ToggleMaximise();
            }}
            title="Maximize / Restore"
            className="w-7 h-7 rounded-lg flex items-center justify-center text-zinc-400 hover:text-white hover:bg-white/10 cursor-pointer transition-colors"
          >
            <Maximize2 className="w-3 h-3" />
          </button>
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              Window.Close();
            }}
            title="Close"
            className="w-7 h-7 rounded-lg border border-transparent flex items-center justify-center text-zinc-400 hover:text-white hover:bg-rose-500/20 hover:border-rose-500/30 cursor-pointer transition-colors"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      </header>

      {/* Search, Filters & Stream Controls */}
      <div className="relative z-10 px-3.5 py-2.5 bg-[#111216]/70 border-b border-white/[0.07] flex flex-wrap items-center justify-between gap-2 shrink-0">
        <div className="flex items-center gap-1.5 flex-wrap min-w-0">
          {/* Search */}
          <div className="relative w-48 sm:w-56">
            <Search className="w-3 h-3 text-zinc-500 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
            <input
              ref={searchInputRef}
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search logs... (Ctrl+F)"
              className="w-full pl-7 pr-7 py-1.5 rounded-xl bg-[#0b0c10] border border-white/10 focus:border-white/30 focus:outline-none text-[11px] font-mono text-white placeholder:text-zinc-600 transition-colors"
            />
            {search && (
              <button
                type="button"
                onClick={() => setSearch('')}
                className="absolute right-2 top-1/2 -translate-y-1/2 text-zinc-500 hover:text-white cursor-pointer"
                title="Clear search"
              >
                <X className="w-3 h-3" />
              </button>
            )}
          </div>

          {/* Filter Pills */}
          <div className="flex items-center gap-1 flex-wrap">
            {FILTER_TABS.map((tab) => {
              const active = filter === tab;
              return (
                <button
                  key={tab}
                  type="button"
                  onClick={() => setFilter(tab)}
                  className={`px-2 py-1 rounded-lg text-[10px] font-mono font-semibold border cursor-pointer transition-colors ${
                    active
                      ? 'bg-white text-black border-white shadow-[0_0_12px_rgba(255,255,255,0.2)]'
                      : 'bg-white/[0.04] text-zinc-400 border-white/10 hover:text-white hover:bg-white/[0.08]'
                  }`}
                >
                  {tab}
                  {tab === 'ERROR' && errorCount > 0 && (
                    <span
                      className={`ml-1 ${
                        active ? 'text-rose-600' : 'text-rose-400'
                      }`}
                    >
                      {errorCount}
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </div>

        {/* Actions */}
        <div className="flex items-center gap-1.5 shrink-0">
          <button
            type="button"
            onClick={() => setPaused((p) => !p)}
            className={`px-2.5 py-1.5 rounded-xl border text-[10.5px] font-medium flex items-center gap-1.5 cursor-pointer transition-colors ${
              paused
                ? 'bg-white text-black border-white font-semibold'
                : 'bg-white/[0.06] hover:bg-white/[0.12] text-zinc-200 border-white/10'
            }`}
          >
            {paused ? <Play className="w-3 h-3" /> : <Pause className="w-3 h-3" />}
            <span>{paused ? 'Resume' : 'Pause'}</span>
          </button>

          <button
            type="button"
            onClick={() => void handleCopy()}
            disabled={filteredLogs.length === 0}
            className="px-2.5 py-1.5 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] border border-white/10 text-zinc-200 text-[10.5px] font-medium flex items-center gap-1.5 cursor-pointer disabled:opacity-40 transition-colors"
          >
            {copied ? (
              <Check className="w-3 h-3 text-emerald-400" />
            ) : (
              <Copy className="w-3 h-3" />
            )}
            <span>{copied ? 'Copied' : 'Copy'}</span>
          </button>

          <button
            type="button"
            onClick={handleClear}
            className="px-2.5 py-1.5 rounded-xl bg-white/[0.06] hover:bg-rose-500/20 border border-white/10 hover:border-rose-500/30 text-zinc-300 hover:text-rose-200 text-[10.5px] font-medium flex items-center gap-1.5 cursor-pointer transition-colors"
          >
            <Trash2 className="w-3 h-3" />
            <span>Clear</span>
          </button>
        </div>
      </div>

      {/* Real-Time Monospace Terminal Viewport */}
      <div className="relative flex-1 min-h-0 bg-[#090a0d]">
        <div
          ref={viewportRef}
          onScroll={handleViewportScroll}
          className="h-full w-full overflow-y-auto px-3 py-2 font-mono text-[11px] leading-[1.55] select-text"
        >
          {filteredLogs.length === 0 ? (
            <div className="h-full flex flex-col items-center justify-center text-center text-zinc-500 space-y-2 select-none">
              <div className="w-10 h-10 rounded-2xl bg-white/[0.04] border border-white/10 flex items-center justify-center">
                <Terminal className="w-4 h-4 text-zinc-400" />
              </div>
              <div className="text-xs font-sans font-medium text-zinc-300">
                {logs.length === 0 ? 'Waiting for live logs...' : 'No logs match the active filter'}
              </div>
              <div className="text-[10.5px] font-sans text-zinc-500">
                Core, Zeltun, TUN, plugin, updater, and runtime events stream here automatically.
              </div>
            </div>
          ) : (
            <div className="space-y-0.5 pb-2">
              {filteredLogs.map((entry, idx) => {
                const isError = entry.level === 'error';
                const isWarn = entry.level === 'warn';
                return (
                  <div
                    key={entry.id}
                    className={`flex items-start gap-2.5 px-2.5 py-1 rounded-lg transition-colors ${
                      isError
                        ? 'bg-rose-500/[0.07] border-l-2 border-rose-400/80 text-rose-200'
                        : isWarn
                        ? 'bg-amber-500/[0.05] border-l-2 border-amber-400/70 text-amber-100'
                        : 'hover:bg-white/[0.03] border-l-2 border-transparent text-zinc-200'
                    }`}
                  >
                    <span className="w-7 text-right text-[9.5px] text-zinc-600 tabular-nums shrink-0 pt-[1px] select-none">
                      {idx + 1}
                    </span>
                    <span className="text-[10px] text-zinc-500 tabular-nums shrink-0 pt-[1px]">
                      {entry.timestamp}
                    </span>
                    <span
                      className={`text-[9px] font-semibold px-1.5 py-[1px] rounded border shrink-0 mt-[1px] ${sourceBadgeClass(
                        entry.source
                      )}`}
                    >
                      {entry.source}
                    </span>
                    <span className="flex-1 min-w-0 break-words whitespace-pre-wrap">
                      {entry.message}
                    </span>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        {/* Floating Jump-to-Latest Button */}
        {!autoScroll && filteredLogs.length > 0 && (
          <button
            type="button"
            onClick={handleJumpLatest}
            className="absolute bottom-3.5 right-4 px-3 py-1.5 rounded-full bg-white text-black text-[10.5px] font-semibold shadow-[0_8px_24px_rgba(0,0,0,0.65)] flex items-center gap-1.5 cursor-pointer hover:bg-zinc-200 transition-colors"
          >
            <ArrowDown className="w-3 h-3 text-black" />
            <span>Jump to Latest</span>
          </button>
        )}
      </div>

      {/* Footer Status Strip */}
      <footer className="h-7 shrink-0 px-3.5 bg-[#111216] border-t border-white/10 flex items-center justify-between text-[10px] font-mono text-zinc-500">
        <div className="flex items-center gap-2">
          <span
            className={`w-1.5 h-1.5 rounded-full ${
              paused ? 'bg-amber-400' : 'bg-emerald-400'
            }`}
          />
          <span>{paused ? 'Stream paused locally' : 'Real-time stream active'}</span>
        </div>
        <div className="flex items-center gap-3">
          <span className="hidden sm:inline">Esc: clear search</span>
          <span>
            Buffer: {logs.length}/{MAX_DEV_LOGS}
          </span>
        </div>
      </footer>
    </div>
  );
};

