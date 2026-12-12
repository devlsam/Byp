import React from 'react';
import { ChevronRight, Globe, RefreshCw, Trash2 } from '../../../icons';
import type { Profile, Subscription } from '../../../../bindings/changeme/internal/storage/models';
import { ProfileRow, type ProfileRowActions } from './ProfileRow';
import type { ProfileDragHandlers } from './useProfileDragReorder';

export interface SubscriptionCardProps {
  sub: Subscription;
  nodes: Profile[];
  isExpanded: boolean;
  isUpdating: boolean;
  pingingMap: Record<string, boolean>;
  connected: boolean;
  activeProfileId: string;
  selectedProfileId: string;
  draggableEnabled?: boolean;
  draggedId?: string | null;
  dropTarget?: { id: string; position: 'above' | 'below' } | null;
  onToggleExpand: (subId: string) => void;
  onUpdateSub: (sub: Subscription, e: React.MouseEvent) => void;
  onDeleteSub: (sub: Subscription, e: React.MouseEvent) => void;
  rowActions: ProfileRowActions;
  dragHandlers?: ProfileDragHandlers;
}

/**
 * Collapsible subscription group card rendering its nested proxy nodes.
 */
export const SubscriptionCard: React.FC<SubscriptionCardProps> = React.memo(
  ({
    sub,
    nodes,
    isExpanded,
    isUpdating,
    pingingMap,
    connected,
    activeProfileId,
    selectedProfileId,
    draggableEnabled = false,
    draggedId = null,
    dropTarget = null,
    onToggleExpand,
    onUpdateSub,
    onDeleteSub,
    rowActions,
    dragHandlers,
  }) => {
    return (
      <div className="contain-row modern-surface rounded-2xl overflow-hidden border border-white/10">
        {/* Subscription Card Header */}
        <div
          onClick={() => onToggleExpand(sub.id)}
          className="p-3 bg-white/[0.02] hover:bg-white/[0.05] flex items-center justify-between cursor-pointer select-none"
        >
          <div className="flex items-center space-x-2.5 min-w-0 pr-2">
            <Globe className="w-4 h-4 text-zinc-300 shrink-0" />
            <div className="min-w-0">
              <div className="flex items-center space-x-2">
                <span className="text-xs font-semibold text-white truncate max-w-[170px]">
                  {sub.name}
                </span>
                <span className="text-[9px] font-mono px-1.5 py-0.5 rounded bg-white/10 text-zinc-300 font-medium border border-white/10 shrink-0">
                  {nodes.length} nodes
                </span>
              </div>
              <div className="text-[10px] text-zinc-500 truncate mt-0.5 max-w-[210px]">
                {sub.url}
              </div>
            </div>
          </div>

          {/* Sub Actions */}
          <div className="flex items-center space-x-1 shrink-0" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              onClick={(e) => onUpdateSub(sub, e)}
              disabled={isUpdating}
              title="Update this subscription"
              className="p-1.5 rounded-lg hover:bg-white/10 text-zinc-400 hover:text-white"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${isUpdating ? 'animate-spin text-white' : ''}`} />
            </button>
            <button
              type="button"
              onClick={(e) => onDeleteSub(sub, e)}
              title="Delete subscription"
              className="p-1.5 rounded-lg hover:bg-rose-950/30 text-zinc-400 hover:text-rose-400"
            >
              <Trash2 className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={() => onToggleExpand(sub.id)}
              className="p-1.5 text-zinc-400 hover:text-white"
            >
              <ChevronRight
                className={`w-3.5 h-3.5 will-change-transform transition-transform duration-200 ${
                  isExpanded ? 'rotate-90' : ''
                }`}
              />
            </button>
          </div>
        </div>

        {/* Expanded Subscription Nodes */}
        {isExpanded && (
          <div className="p-2 space-y-1.5 border-t border-white/5 bg-black/20">
            {nodes.length === 0 ? (
              <div className="text-center py-3 text-[11px] text-zinc-500">
                No nodes found in this subscription. Click Refresh above.
              </div>
            ) : (
              nodes.map((p) => (
                <ProfileRow
                  key={p.id}
                  profile={p}
                  isSelected={selectedProfileId === p.id}
                  isActiveRunning={connected && activeProfileId === p.id}
                  isPinging={Boolean(pingingMap[p.id])}
                  compact
                  draggableEnabled={draggableEnabled}
                  isDragging={draggedId === p.id}
                  dropPosition={dropTarget?.id === p.id ? dropTarget.position : null}
                  actions={rowActions}
                  dragHandlers={dragHandlers}
                />
              ))
            )}
          </div>
        )}
      </div>
    );
  }
);

SubscriptionCard.displayName = 'SubscriptionCard';
