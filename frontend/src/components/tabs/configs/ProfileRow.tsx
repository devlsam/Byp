import React, { useMemo } from 'react';
import { GripVertical, Star, StarOutline, MoreVertical } from '../../../icons';
import type { Profile } from '../../../../bindings/changeme/internal/storage/models';
import { extractProfileBadges, formatDisplayName } from '../../../utils/profileParser';
import type { ProfileDragHandlers } from './useProfileDragReorder';

export interface ProfileRowActions {
  onSelect: (id: string) => void;
  onPing: (id: string, e: React.MouseEvent) => void;
  onEdit: (p: Profile, e?: React.MouseEvent) => void;
  onToggleFavorite: (p: Profile, e: React.MouseEvent) => void;
  onOpenContextMenu: (p: Profile, x: number, y: number) => void;
}

export interface ProfileRowProps {
  profile: Profile;
  isSelected: boolean;
  isActiveRunning: boolean;
  isPinging: boolean;
  compact?: boolean;
  subName?: string | null;
  draggableEnabled?: boolean;
  isDragging?: boolean;
  dropPosition?: 'above' | 'below' | null;
  actions: ProfileRowActions;
  dragHandlers?: ProfileDragHandlers;
}

/**
 * Single proxy configuration row shared across All, Favorites, Custom, and Subscription views.
 * Keeps controls ultra-compact ([Ping] [Star] [⋮]) with right-click context menu & drag-and-drop reorder.
 */
export const ProfileRow: React.FC<ProfileRowProps> = React.memo(
  ({
    profile,
    isSelected,
    isActiveRunning,
    isPinging,
    compact = false,
    subName,
    draggableEnabled = false,
    isDragging = false,
    dropPosition = null,
    actions,
    dragHandlers,
  }) => {
    const badges = useMemo(
      () => extractProfileBadges(profile),
      [profile.outboundJson, profile.protocol, profile.chainProfileId]
    );
    const displayName = useMemo(
      () => formatDisplayName(profile.name) || profile.server || profile.protocol,
      [profile.name, profile.server, profile.protocol]
    );

    const surfaceClass = isSelected
      ? isActiveRunning
        ? 'modern-surface-active border-white/45 shadow-[0_0_20px_rgba(255,255,255,0.08)]'
        : 'modern-surface-active'
      : compact
        ? isActiveRunning
          ? 'bg-white/[0.04] hover:bg-white/[0.07] border border-white/15'
          : 'bg-white/[0.03] hover:bg-white/[0.06] border border-white/5'
        : isActiveRunning
          ? 'modern-surface-interactive border-white/15'
          : 'modern-surface-interactive';

    const metaParts: string[] = [profile.protocol.toUpperCase()];
    if (
      badges.network &&
      badges.network !== 'raw' &&
      badges.network !== 'tcp' &&
      badges.network !== profile.protocol
    ) {
      metaParts.push(badges.network.toUpperCase());
    }
    if (badges.security && badges.security !== 'none') {
      metaParts.push(badges.security.toUpperCase());
    }

    const handleContextMenu = (e: React.MouseEvent) => {
      e.preventDefault();
      e.stopPropagation();
      actions.onOpenContextMenu(profile, e.clientX, e.clientY);
    };

    const handleMoreClick = (e: React.MouseEvent<HTMLButtonElement>) => {
      e.stopPropagation();
      const rect = e.currentTarget.getBoundingClientRect();
      actions.onOpenContextMenu(profile, rect.right - 190, rect.bottom + 4);
    };

    return (
      <div
        draggable={draggableEnabled}
        onDragStart={(e) => draggableEnabled && dragHandlers?.onDragStart(profile.id, e)}
        onDragOver={(e) => draggableEnabled && dragHandlers?.onDragOver(profile.id, e)}
        onDragLeave={() => draggableEnabled && dragHandlers?.onDragLeave(profile.id)}
        onDrop={(e) => draggableEnabled && dragHandlers?.onDrop(profile.id, e)}
        onDragEnd={() => dragHandlers?.onDragEnd()}
        onClick={() => actions.onSelect(profile.id)}
        onDoubleClick={(e) => actions.onEdit(profile, e)}
        onContextMenu={handleContextMenu}
        className={`relative contain-row ${compact ? 'p-2.5 rounded-xl' : 'p-2.5 px-3 rounded-2xl'} cursor-pointer flex items-center justify-between gap-2 group transition-opacity ${surfaceClass} ${
          isDragging ? 'opacity-40 scale-[0.99]' : ''
        }`}
      >
        {/* Crisp Drag Drop Insertion Line */}
        {dropPosition === 'above' && (
          <div className="pointer-events-none absolute -top-[3px] left-3 right-3 h-[2px] rounded-full bg-white shadow-[0_0_8px_rgba(255,255,255,0.9)] z-10" />
        )}
        {dropPosition === 'below' && (
          <div className="pointer-events-none absolute -bottom-[3px] left-3 right-3 h-[2px] rounded-full bg-white shadow-[0_0_8px_rgba(255,255,255,0.9)] z-10" />
        )}

        <div className="flex items-center space-x-2 min-w-0 flex-1">
          {draggableEnabled && (
            <div
              title="Drag to reorder"
              className="text-zinc-600 group-hover:text-zinc-400 cursor-grab active:cursor-grabbing shrink-0 -ml-0.5 py-1"
            >
              <GripVertical className="w-2.5 h-3" />
            </div>
          )}

          <div
            className={`${compact ? 'w-1.5 h-1.5' : 'w-2 h-2'} rounded-full shrink-0 ${
              isSelected
                ? isActiveRunning
                  ? 'bg-white shadow-[0_0_6px_rgba(255,255,255,0.9)]'
                  : 'bg-white'
                : isActiveRunning
                  ? 'bg-transparent border-[1.5px] border-white shadow-[0_0_6px_rgba(255,255,255,0.75)]'
                  : 'bg-white/20'
            }`}
          />

          <div className="min-w-0 flex-1">
            <div className="flex items-center space-x-1.5 min-w-0">
              <div
                className="text-xs font-semibold text-white truncate leading-snug"
                title={displayName}
                dir="auto"
              >
                {displayName}
              </div>
              {isActiveRunning && (
                <span className="text-[8px] font-mono uppercase px-1.5 py-0.2 rounded bg-white text-black font-bold tracking-wider shrink-0">
                  ACTIVE
                </span>
              )}
              {badges.isChained && (
                <span className="text-[8px] font-mono uppercase px-1 py-0.2 rounded bg-white/15 text-zinc-200 border border-white/15 shrink-0">
                  CHAIN
                </span>
              )}
              {badges.hasFragment && (
                <span className="text-[8px] font-mono uppercase px-1 py-0.2 rounded bg-white/10 text-zinc-300 border border-white/10 shrink-0">
                  FRAG
                </span>
              )}
              {badges.hasNoise && (
                <span className="text-[8px] font-mono uppercase px-1 py-0.2 rounded bg-white/10 text-zinc-300 border border-white/10 shrink-0">
                  NOISE
                </span>
              )}
            </div>
            <div className="flex items-center space-x-1.5 text-[10px] text-zinc-400 font-mono mt-0.5 min-w-0">
              <span className="text-[9px] font-mono uppercase px-1.5 py-0.2 rounded bg-white/10 text-zinc-300 font-semibold border border-white/10 shrink-0">
                {metaParts.join('·')}
              </span>
              {!compact &&
                (subName ? (
                  <span
                    className="text-[9px] font-sans font-medium px-1.5 py-0.2 rounded bg-zinc-800 text-zinc-300 border border-white/10 truncate max-w-[78px] md:max-w-[160px] shrink-0"
                    title={`Subscription: ${subName}`}
                  >
                    {subName}
                  </span>
                ) : (
                  <span className="text-[9px] font-mono px-1 py-0.2 rounded bg-white/5 text-zinc-500 border border-white/5 shrink-0">
                    manual
                  </span>
                ))}
              {profile.server && (
                <span className="truncate text-zinc-400 font-mono text-[10px]">
                  {profile.server}
                  {profile.port > 0 ? `:${profile.port}` : ''}
                </span>
              )}
            </div>
          </div>
        </div>

        <div className="flex items-center space-x-1 shrink-0">
          <button
            type="button"
            onClick={(e) => actions.onPing(profile.id, e)}
            className={`text-[9px] font-mono font-medium px-2 py-0.5 rounded-lg border ${
              isPinging
                ? 'bg-black/20 text-white/50 border-white/15'
                : profile.ping > 0
                  ? 'bg-black/60 border-white/20 text-white'
                  : 'bg-black/40 border-white/10 text-white/40 hover:text-white'
            }`}
          >
            {isPinging ? '...' : profile.ping > 0 ? `${profile.ping}ms` : 'Ping'}
          </button>

          <button
            type="button"
            onClick={(e) => actions.onToggleFavorite(profile, e)}
            title={profile.favorite ? 'Remove from Favorites' : 'Add to Favorites'}
            className={`p-1 rounded-lg hover:bg-white/10 transition-colors ${
              profile.favorite
                ? 'text-amber-300'
                : 'text-zinc-500 opacity-50 group-hover:opacity-100 hover:text-zinc-200'
            }`}
          >
            {profile.favorite ? (
              <Star className="w-3.5 h-3.5" />
            ) : (
              <StarOutline className="w-3.5 h-3.5" />
            )}
          </button>

          <button
            type="button"
            onClick={handleMoreClick}
            title="More Options (or Right-Click row)"
            className="p-1 rounded-lg hover:bg-white/10 text-zinc-400 hover:text-white"
          >
            <MoreVertical className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>
    );
  }
);

ProfileRow.displayName = 'ProfileRow';
