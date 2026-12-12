import React, { useLayoutEffect, useRef, useState, useEffect } from 'react';
import { createPortal } from 'react-dom';
import type { Profile } from '../../../../bindings/changeme/internal/storage/models';
import {
  Plug,
  Star,
  StarOutline,
  Wifi,
  Edit,
  LinkIcon,
  Clone,
  ArrowUp,
  ArrowDown,
  Trash2,
} from '../../../icons';
import { formatDisplayName } from '../../../utils/profileParser';

export interface ProfileContextMenuProps {
  profile: Profile;
  x: number;
  y: number;
  isActiveRunning: boolean;
  canMoveUp: boolean;
  canMoveDown: boolean;
  onClose: () => void;
  onConnectToggle: (id: string) => void;
  onToggleFavorite: (profile: Profile) => void;
  onPing: (id: string) => void;
  onEdit: (profile: Profile) => void;
  onCopyLink: (profile: Profile) => void;
  onDuplicate: (profile: Profile) => void;
  onMoveStep: (id: string, dir: 'up' | 'down') => void;
  onDelete: (id: string) => void;
}

/**
 * Floating context menu rendered in a portal and clamped strictly inside the viewport
 * so long config lists near edges never clip menu actions.
 */
export const ProfileContextMenu: React.FC<ProfileContextMenuProps> = ({
  profile,
  x,
  y,
  isActiveRunning,
  canMoveUp,
  canMoveDown,
  onClose,
  onConnectToggle,
  onToggleFavorite,
  onPing,
  onEdit,
  onCopyLink,
  onDuplicate,
  onMoveStep,
  onDelete,
}) => {
  const menuRef = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ left: number; top: number }>({ left: x, top: y });

  useLayoutEffect(() => {
    const el = menuRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const pad = 8;
    const maxLeft = Math.max(pad, window.innerWidth - rect.width - pad);
    const maxTop = Math.max(pad, window.innerHeight - rect.height - pad);
    setPos({
      left: Math.max(pad, Math.min(x, maxLeft)),
      top: Math.max(pad, Math.min(y, maxTop)),
    });
  }, [x, y]);

  useEffect(() => {
    const handleOutside = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        onClose();
      }
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    const handleScroll = () => onClose();

    window.addEventListener('mousedown', handleOutside, true);
    window.addEventListener('keydown', handleKey);
    window.addEventListener('scroll', handleScroll, true);
    return () => {
      window.removeEventListener('mousedown', handleOutside, true);
      window.removeEventListener('keydown', handleKey);
      window.removeEventListener('scroll', handleScroll, true);
    };
  }, [onClose]);

  const run = (fn: () => void) => {
    onClose();
    fn();
  };

  const displayName = formatDisplayName(profile.name) || profile.server || profile.protocol;

  return createPortal(
    <div
      ref={menuRef}
      style={{ left: pos.left, top: pos.top }}
      onContextMenu={(e) => e.preventDefault()}
      className="fixed z-[90] w-[198px] bg-[#16181e]/95 backdrop-blur-xl border border-white/15 rounded-2xl shadow-2xl p-1.5 text-xs select-none"
    >
      {/* Header */}
      <div className="px-2.5 py-1.5 border-b border-white/10 mb-1 flex items-center justify-between gap-1.5">
        <span className="text-[10.5px] font-semibold text-zinc-200 truncate" dir="auto" title={displayName}>
          {displayName}
        </span>
        <span className="text-[8.5px] font-mono uppercase px-1.5 py-0.5 rounded bg-white/10 text-zinc-400 shrink-0">
          {profile.protocol}
        </span>
      </div>

      {/* Primary Connection */}
      <button
        type="button"
        onClick={() => run(() => onConnectToggle(profile.id))}
        className="w-full text-left px-2.5 py-1.5 rounded-xl hover:bg-white/[0.1] text-white font-medium flex items-center space-x-2"
      >
        <Plug className="w-3.5 h-3.5 text-zinc-300 shrink-0" />
        <span>{isActiveRunning ? 'Disconnect Node' : 'Connect Node'}</span>
      </button>

      {/* Favorite */}
      <button
        type="button"
        onClick={() => run(() => onToggleFavorite(profile))}
        className="w-full text-left px-2.5 py-1.5 rounded-xl hover:bg-white/[0.08] text-zinc-200 flex items-center space-x-2"
      >
        {profile.favorite ? (
          <Star className="w-3.5 h-3.5 text-amber-300 shrink-0" />
        ) : (
          <StarOutline className="w-3.5 h-3.5 text-zinc-400 shrink-0" />
        )}
        <span>{profile.favorite ? 'Remove Favorite' : 'Add to Favorites'}</span>
      </button>

      {/* Ping */}
      <button
        type="button"
        onClick={() => run(() => onPing(profile.id))}
        className="w-full text-left px-2.5 py-1.5 rounded-xl hover:bg-white/[0.08] text-zinc-200 flex items-center space-x-2"
      >
        <Wifi className="w-3.5 h-3.5 text-zinc-400 shrink-0" />
        <span>Ping Node</span>
      </button>

      <div className="my-1 border-t border-white/10" />

      {/* Edit / Copy / Duplicate */}
      <button
        type="button"
        onClick={() => run(() => onEdit(profile))}
        className="w-full text-left px-2.5 py-1.5 rounded-xl hover:bg-white/[0.08] text-zinc-200 flex items-center space-x-2"
      >
        <Edit className="w-3.5 h-3.5 text-zinc-400 shrink-0" />
        <span>Edit Config</span>
      </button>

      <button
        type="button"
        onClick={() => run(() => onCopyLink(profile))}
        className="w-full text-left px-2.5 py-1.5 rounded-xl hover:bg-white/[0.08] text-zinc-200 flex items-center space-x-2"
      >
        <LinkIcon className="w-3.5 h-3.5 text-zinc-400 shrink-0" />
        <span>Copy Share Link</span>
      </button>

      <button
        type="button"
        onClick={() => run(() => onDuplicate(profile))}
        className="w-full text-left px-2.5 py-1.5 rounded-xl hover:bg-white/[0.08] text-zinc-200 flex items-center space-x-2"
      >
        <Clone className="w-3.5 h-3.5 text-zinc-400 shrink-0" />
        <span>Duplicate</span>
      </button>

      {/* Move Up / Move Down */}
      {(canMoveUp || canMoveDown) && (
        <>
          <div className="my-1 border-t border-white/10" />
          <div className="grid grid-cols-2 gap-1">
            <button
              type="button"
              disabled={!canMoveUp}
              onClick={() => run(() => onMoveStep(profile.id, 'up'))}
              className="px-2 py-1.5 rounded-xl hover:bg-white/[0.08] text-zinc-200 disabled:opacity-30 disabled:pointer-events-none flex items-center justify-center space-x-1"
            >
              <ArrowUp className="w-3 h-3" />
              <span className="text-[11px]">Up</span>
            </button>
            <button
              type="button"
              disabled={!canMoveDown}
              onClick={() => run(() => onMoveStep(profile.id, 'down'))}
              className="px-2 py-1.5 rounded-xl hover:bg-white/[0.08] text-zinc-200 disabled:opacity-30 disabled:pointer-events-none flex items-center justify-center space-x-1"
            >
              <ArrowDown className="w-3 h-3" />
              <span className="text-[11px]">Down</span>
            </button>
          </div>
        </>
      )}

      <div className="my-1 border-t border-white/10" />

      {/* Delete */}
      <button
        type="button"
        onClick={() => run(() => onDelete(profile.id))}
        className="w-full text-left px-2.5 py-1.5 rounded-xl hover:bg-rose-500/15 text-rose-400 flex items-center space-x-2 font-medium"
      >
        <Trash2 className="w-3.5 h-3.5 shrink-0" />
        <span>Delete</span>
      </button>
    </div>,
    document.body
  );
};

