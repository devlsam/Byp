import React from 'react';
import { Window } from '@wailsio/runtime';
import { AppService } from '../../../bindings/changeme';
import { Minus, WindowCompactIcon, WindowExpandIcon, X } from '../../icons';
import { startWindowDrag, WAILS_DRAG_STYLE } from '../../utils/platform';

interface TitleBarProps {
  isWide: boolean;
  onToggleWide: () => void;
  isToggling?: boolean;
}

/**
 * Top draggable window header with custom minimize, size-mode toggle, and close-to-tray controls.
 */
export const TitleBar: React.FC<TitleBarProps> = React.memo(
  ({ isWide, onToggleWide, isToggling = false }) => {
    return (
      <header
        onMouseDown={(e) => startWindowDrag(e, 'button, .wails-no-drag')}
        style={WAILS_DRAG_STYLE}
        className="h-10 shrink-0 bg-[#111216] flex items-center justify-end px-3 z-50 select-none wails-drag cursor-default"
      >
        {/* Window controls (Minimise, Size Toggle & Close) */}
        <div className="flex items-center space-x-1.5 wails-no-drag pointer-events-auto">
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              Window.Minimise();
            }}
            title="Minimize"
            aria-label="Minimize window"
            className="w-6 h-6 rounded-md flex items-center justify-center text-zinc-400 hover:text-white hover:bg-white/10 cursor-pointer"
          >
            <Minus className="w-3.5 h-3.5" />
          </button>
          <button
            type="button"
            disabled={isToggling}
            onClick={(e) => {
              e.stopPropagation();
              onToggleWide();
            }}
            title={isWide ? 'Compact View' : 'Landscape View'}
            aria-label={isWide ? 'Switch to Compact View' : 'Switch to Landscape View'}
            className="w-6 h-6 rounded-md flex items-center justify-center text-zinc-400 hover:text-white hover:bg-white/10 cursor-pointer disabled:opacity-50"
          >
            {isWide ? (
              <WindowCompactIcon className="w-3.5 h-3.5" />
            ) : (
              <WindowExpandIcon className="w-3.5 h-3.5" />
            )}
          </button>
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              if (new URLSearchParams(window.location.search).has('tab')) {
                void AppService.HideWindow();
              } else {
                Window.Hide();
              }
            }}
            title="Close to Tray"
            aria-label="Close window to tray"
            className="w-6 h-6 rounded-md border border-transparent flex items-center justify-center text-zinc-400 hover:text-white hover:bg-rose-500/20 hover:border-rose-500/30 cursor-pointer"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      </header>
    );
  }
);

TitleBar.displayName = 'TitleBar';
