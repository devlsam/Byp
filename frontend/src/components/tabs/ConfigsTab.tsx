import React, { useState, useMemo, useCallback } from 'react';
import {
  Server,
  Globe,
  Edit,
  Trash2,
  RefreshCw,
  Plus,
  Wifi,
  Search,
  ArrowUpDown,
  Star,
} from '../../icons';
import type { Profile, Subscription } from '../../../bindings/changeme/internal/storage/models';
import { ProfileRow, type ProfileRowActions } from './configs/ProfileRow';
import { SubscriptionCard } from './configs/SubscriptionCard';
import { ProfileContextMenu } from './configs/ProfileContextMenu';
import { useProfileDragReorder } from './configs/useProfileDragReorder';

export interface ConfigProfileActions {
  setSelectedProfileId: (id: string) => void;
  onConnectProfile: (id: string) => void;
  onPing: (id: string, e?: React.MouseEvent) => void;
  onPingAll: () => void;
  onDeleteProfile: (id: string, e?: React.MouseEvent) => void;
  onClearAllProfiles: () => void;
  onOpenEditModal: (p: Profile, e?: React.MouseEvent) => void;
  onImportClipboardDirect: () => void;
  onOpenCreateCustom: () => void;
  onCopyLink: (p: Profile, e?: React.MouseEvent) => void;
  onDuplicate: (p: Profile, e?: React.MouseEvent) => void;
  onToggleFavorite: (p: Profile, e?: React.MouseEvent) => void;
  onReorderProfile: (draggedId: string, targetId: string, position: 'above' | 'below') => void;
  onMoveProfileStep: (id: string, dir: 'up' | 'down', visibleIds: string[]) => void;
}

export interface ConfigSubscriptionActions {
  onOpenSubModal: () => void;
  onUpdateSingleSubscription: (s: Subscription, e: React.MouseEvent) => void;
  onDeleteSubscription: (s: Subscription, e: React.MouseEvent) => void;
  onUpdateAllSubscriptions: () => void;
}

interface ConfigsTabProps {
  configViewMode: 'all' | 'favorites' | 'subs' | 'manual';
  setConfigViewMode: (mode: 'all' | 'favorites' | 'subs' | 'manual') => void;
  profiles: Profile[];
  subscriptions: Subscription[];
  favoriteProfiles: Profile[];
  manualProfiles: Profile[];
  filteredProfiles: Profile[];
  searchQuery: string;
  setSearchQuery: (query: string) => void;
  protocolFilter: string;
  setProtocolFilter: (proto: string) => void;
  sortByPing: boolean;
  setSortByPing: (sort: boolean) => void;
  availableProtocols: string[];
  updatingSubs: boolean;
  updatingSubId: string | null;
  pingingMap: Record<string, boolean>;
  pingingAll: boolean;
  connected: boolean;
  activeProfileId: string;
  selectedProfileId: string;
  profileActions: ConfigProfileActions;
  subActions: ConfigSubscriptionActions;
}

/**
 * Configurations and subscriptions manager tab with Favorites, Drag & Drop reorder, and Right-Click Context Menu.
 */
export const ConfigsTab: React.FC<ConfigsTabProps> = React.memo(
  ({
    configViewMode,
    setConfigViewMode,
    profiles,
    subscriptions,
    favoriteProfiles,
    manualProfiles,
    filteredProfiles,
    searchQuery,
    setSearchQuery,
    protocolFilter,
    setProtocolFilter,
    sortByPing,
    setSortByPing,
    availableProtocols,
    updatingSubs,
    updatingSubId,
    pingingMap,
    pingingAll,
    connected,
    activeProfileId,
    selectedProfileId,
    profileActions,
    subActions,
  }) => {
    const [expandedSubs, setExpandedSubs] = useState<Record<string, boolean>>({});
    const [contextMenu, setContextMenu] = useState<{ profile: Profile; x: number; y: number } | null>(
      null
    );

    const draggableEnabled = !sortByPing;
    const { draggedId, dropTarget, dragHandlers } = useProfileDragReorder(
      profileActions.onReorderProfile
    );

    const handleToggleSubExpand = useCallback((subId: string) => {
      setExpandedSubs((prev) => ({
        ...prev,
        [subId]: prev[subId] === false,
      }));
    }, []);

    const subNameMap = useMemo(() => {
      const map: Record<string, string> = {};
      subscriptions.forEach((s) => {
        map[s.id] = s.name;
      });
      return map;
    }, [subscriptions]);

    const nodesBySub = useMemo(() => {
      const map: Record<string, Profile[]> = {};
      filteredProfiles.forEach((p) => {
        if (p.subscriptionId) {
          (map[p.subscriptionId] ||= []).push(p);
        }
      });
      return map;
    }, [filteredProfiles]);

    const totalFavoriteCount = useMemo(
      () => profiles.filter((p) => p.favorite).length,
      [profiles]
    );

    const visibleIds = useMemo(() => {
      if (configViewMode === 'favorites') return favoriteProfiles.map((p) => p.id);
      if (configViewMode === 'manual') return manualProfiles.map((p) => p.id);
      if (configViewMode === 'subs') {
        return contextMenu?.profile.subscriptionId
          ? (nodesBySub[contextMenu.profile.subscriptionId] || []).map((p) => p.id)
          : [];
      }
      return filteredProfiles.map((p) => p.id);
    }, [configViewMode, favoriteProfiles, manualProfiles, filteredProfiles, nodesBySub, contextMenu]);

    const handleOpenContextMenu = useCallback((p: Profile, x: number, y: number) => {
      setContextMenu({ profile: p, x, y });
    }, []);

    const handleCloseContextMenu = useCallback(() => {
      setContextMenu(null);
    }, []);

    const rowActions = useMemo<ProfileRowActions>(
      () => ({
        onSelect: profileActions.setSelectedProfileId,
        onPing: profileActions.onPing,
        onEdit: profileActions.onOpenEditModal,
        onToggleFavorite: profileActions.onToggleFavorite,
        onOpenContextMenu: handleOpenContextMenu,
      }),
      [
        profileActions.setSelectedProfileId,
        profileActions.onPing,
        profileActions.onOpenEditModal,
        profileActions.onToggleFavorite,
        handleOpenContextMenu,
      ]
    );

    const contextMenuProfile = useMemo(() => {
      if (!contextMenu) return null;
      return profiles.find((p) => p.id === contextMenu.profile.id) || contextMenu.profile;
    }, [contextMenu, profiles]);

    const contextMenuIdx = contextMenuProfile ? visibleIds.indexOf(contextMenuProfile.id) : -1;

    const renderProfileRows = (list: Profile[], showSubName: boolean) =>
      list.map((p) => (
        <ProfileRow
          key={p.id}
          profile={p}
          isSelected={selectedProfileId === p.id}
          isActiveRunning={connected && activeProfileId === p.id}
          isPinging={Boolean(pingingMap[p.id])}
          subName={showSubName && p.subscriptionId ? subNameMap[p.subscriptionId] : null}
          draggableEnabled={draggableEnabled}
          isDragging={draggedId === p.id}
          dropPosition={dropTarget?.id === p.id ? dropTarget.position : null}
          actions={rowActions}
          dragHandlers={dragHandlers}
        />
      ));

    return (
      <div className="flex-1 flex flex-col p-5 space-y-3 overflow-hidden">
        {/* Header */}
        <div className="flex items-center justify-between gap-1.5 shrink-0 min-w-0">
          <span className="text-sm font-semibold text-white tracking-tight whitespace-nowrap truncate min-w-0">
            {configViewMode === 'subs'
              ? `Subs (${subscriptions.length})`
              : configViewMode === 'favorites'
                ? `Favorites (${favoriteProfiles.length})`
                : configViewMode === 'manual'
                  ? `Custom (${manualProfiles.length})`
                  : `Configs (${profiles.length})`}
          </span>
          <div className="flex items-center gap-1 shrink-0">
            {configViewMode === 'subs' ? (
              <>
                <button
                  onClick={subActions.onUpdateAllSubscriptions}
                  disabled={updatingSubs || subscriptions.length === 0}
                  title="Update All Subscriptions"
                  className="px-2.5 py-1 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] text-white text-[11px] font-medium border border-white/10 flex items-center space-x-1 whitespace-nowrap"
                >
                  <RefreshCw className={`w-3 h-3 ${updatingSubs ? 'animate-spin text-white' : ''}`} />
                  <span>{updatingSubs ? 'Syncing...' : 'Update'}</span>
                </button>
                <button
                  onClick={subActions.onOpenSubModal}
                  title="Add Subscription"
                  className="px-2.5 py-1 rounded-xl bg-white hover:bg-slate-200 text-black text-[11px] font-semibold flex items-center space-x-1 shadow-md whitespace-nowrap"
                >
                  <Plus className="w-3 h-3" />
                  <span>Add Sub</span>
                </button>
              </>
            ) : (
              <>
                {profiles.length > 0 && (
                  <button
                    onClick={profileActions.onClearAllProfiles}
                    title="Delete All Configurations"
                    className="p-1.5 rounded-xl bg-rose-500/15 hover:bg-rose-500/25 text-rose-300 border border-rose-500/25 flex items-center justify-center shrink-0"
                  >
                    <Trash2 className="w-3.5 h-3.5 text-rose-400" />
                  </button>
                )}
                <button
                  onClick={profileActions.onPingAll}
                  disabled={pingingAll || profiles.length === 0}
                  title="Ping All Nodes"
                  className="px-2 py-1 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] text-white text-[11px] font-medium border border-white/10 flex items-center space-x-1 whitespace-nowrap shrink-0"
                >
                  <Wifi className={`w-3 h-3 ${pingingAll ? 'text-white opacity-70' : ''}`} />
                  <span>Ping</span>
                </button>
                <button
                  onClick={profileActions.onOpenCreateCustom}
                  title="Create Custom Configuration"
                  className="p-1.5 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] text-white border border-white/10 flex items-center justify-center shrink-0"
                >
                  <Edit className="w-3.5 h-3.5" />
                </button>
                <button
                  onClick={profileActions.onImportClipboardDirect}
                  title="Import Configuration"
                  className="px-2.5 py-1 rounded-xl bg-white hover:bg-slate-200 text-black text-[11px] font-semibold flex items-center space-x-1 shadow-md whitespace-nowrap shrink-0"
                >
                  <Plus className="w-3 h-3" />
                  <span>Add</span>
                </button>
              </>
            )}
          </div>
        </div>

        {/* Unified Toolbar: Segment Switcher & Search / Sort */}
        <div className="space-y-3 md:space-y-0 md:flex md:items-center md:gap-2 shrink-0">
          {/* View Mode Segment Switcher */}
          <div className="grid grid-cols-4 gap-0.5 bg-[#121317] p-1 rounded-2xl border border-white/10 shrink-0 md:w-[272px]">
            <button
              type="button"
              onClick={() => setConfigViewMode('all')}
              className={`py-1.5 px-1 rounded-xl text-[10.5px] font-medium flex items-center justify-center space-x-1 whitespace-nowrap ${
                configViewMode === 'all'
                  ? 'bg-white text-black font-semibold shadow-sm'
                  : 'text-zinc-400 hover:text-white'
              }`}
            >
              <Server className="w-2.5 h-2.5 shrink-0" />
              <span>All ({profiles.length})</span>
            </button>
            <button
              type="button"
              onClick={() => setConfigViewMode('favorites')}
              className={`py-1.5 px-1 rounded-xl text-[10.5px] font-medium flex items-center justify-center space-x-1 whitespace-nowrap ${
                configViewMode === 'favorites'
                  ? 'bg-white text-black font-semibold shadow-sm'
                  : 'text-zinc-400 hover:text-white'
              }`}
            >
              <Star
                className={`w-2.5 h-2.5 shrink-0 ${
                  configViewMode === 'favorites' ? 'text-black' : 'text-amber-300/80'
                }`}
              />
              <span>Fav ({totalFavoriteCount})</span>
            </button>
            <button
              type="button"
              onClick={() => setConfigViewMode('subs')}
              className={`py-1.5 px-1 rounded-xl text-[10.5px] font-medium flex items-center justify-center space-x-1 whitespace-nowrap ${
                configViewMode === 'subs'
                  ? 'bg-white text-black font-semibold shadow-sm'
                  : 'text-zinc-400 hover:text-white'
              }`}
            >
              <Globe className="w-2.5 h-2.5 shrink-0" />
              <span>Subs ({subscriptions.length})</span>
            </button>
            <button
              type="button"
              onClick={() => setConfigViewMode('manual')}
              className={`py-1.5 px-1 rounded-xl text-[10.5px] font-medium flex items-center justify-center space-x-1 whitespace-nowrap ${
                configViewMode === 'manual'
                  ? 'bg-white text-black font-semibold shadow-sm'
                  : 'text-zinc-400 hover:text-white'
              }`}
            >
              <Edit className="w-2.5 h-2.5 shrink-0" />
              <span>Custom</span>
            </button>
          </div>

          {/* Search Input & Sort Toggle */}
          <div className="flex items-center space-x-1.5 shrink-0 md:flex-1 md:min-w-0">
            <div className="relative flex-1 min-w-0">
              <Search className="absolute left-3 top-2.5 w-3.5 h-3.5 text-zinc-500 pointer-events-none" />
              <input
                type="text"
                placeholder={
                  configViewMode === 'subs' ? 'Search subscriptions or nodes...' : 'Search configs...'
                }
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="w-full modern-surface rounded-2xl pl-9 pr-3.5 py-2 text-xs text-white font-normal placeholder-zinc-500 focus:outline-none focus:border-white/30"
              />
            </div>
            {configViewMode !== 'subs' && (
              <button
                type="button"
                onClick={() => setSortByPing(!sortByPing)}
                title={
                  sortByPing
                    ? 'Sorting by fastest ping (disable to drag-reorder)'
                    : 'Sort by Fastest Ping'
                }
                className={`px-2.5 py-2 rounded-2xl border text-[11px] font-medium flex items-center space-x-1 shrink-0 transition-colors ${
                  sortByPing
                    ? 'bg-white text-black border-white font-semibold'
                    : 'modern-surface text-zinc-400 hover:text-white border-white/10'
                }`}
              >
                <ArrowUpDown className="w-3 h-3" />
                <span>Ping</span>
              </button>
            )}
          </div>
        </div>

        {/* Protocol Filter Pills */}
        {configViewMode !== 'subs' && availableProtocols.length > 1 && (
          <div className="flex items-center space-x-1 overflow-x-auto pb-0.5 shrink-0">
            {['all', ...availableProtocols].map((proto) => (
              <button
                key={proto}
                type="button"
                onClick={() => setProtocolFilter(proto)}
                className={`px-2 py-0.5 rounded-lg text-[10px] font-mono uppercase border shrink-0 transition-colors ${
                  protocolFilter === proto
                    ? 'bg-white text-black border-white font-semibold'
                    : 'bg-white/[0.04] text-zinc-400 border-white/10 hover:text-white'
                }`}
              >
                {proto}
              </button>
            ))}
          </div>
        )}

        {/* Content List Area */}
        <div className="flex-1 overflow-y-auto space-y-2 pr-0.5">
          {configViewMode === 'subs' &&
            (subscriptions.length === 0 ? (
              <div className="py-14 flex flex-col items-center justify-center text-center modern-surface rounded-2xl">
                <Globe className="w-7 h-7 text-zinc-500 mb-2" />
                <p className="text-xs font-semibold text-white">No Subscriptions Added</p>
                <p className="text-[10px] text-zinc-400 font-normal mt-0.5 max-w-xs mb-3">
                  Add a subscription link to automatically sync and keep nodes updated.
                </p>
                <button
                  onClick={subActions.onOpenSubModal}
                  className="px-3.5 py-1.5 rounded-xl bg-white text-black text-xs font-semibold hover:bg-slate-200 flex items-center space-x-1"
                >
                  <Plus className="w-3 h-3" />
                  <span>Add Subscription</span>
                </button>
              </div>
            ) : (
              subscriptions
                .filter((s) => {
                  if (!searchQuery) return true;
                  const q = searchQuery.toLowerCase();
                  return (
                    s.name.toLowerCase().includes(q) || (nodesBySub[s.id]?.length ?? 0) > 0
                  );
                })
                .map((sub) => (
                  <SubscriptionCard
                    key={sub.id}
                    sub={sub}
                    nodes={nodesBySub[sub.id] || []}
                    isExpanded={expandedSubs[sub.id] !== false}
                    isUpdating={updatingSubId === sub.id}
                    pingingMap={pingingMap}
                    connected={connected}
                    activeProfileId={activeProfileId}
                    selectedProfileId={selectedProfileId}
                    draggableEnabled={draggableEnabled}
                    draggedId={draggedId}
                    dropTarget={dropTarget}
                    onToggleExpand={handleToggleSubExpand}
                    onUpdateSub={subActions.onUpdateSingleSubscription}
                    onDeleteSub={subActions.onDeleteSubscription}
                    rowActions={rowActions}
                    dragHandlers={dragHandlers}
                  />
                ))
            ))}

          {configViewMode === 'favorites' &&
            (favoriteProfiles.length === 0 ? (
              <div className="py-14 flex flex-col items-center justify-center text-center modern-surface rounded-2xl">
                <Star className="w-7 h-7 text-zinc-500 mb-2" />
                <p className="text-xs font-semibold text-white">No Favorite Configs</p>
                <p className="text-[10px] text-zinc-400 font-normal mt-0.5 max-w-xs">
                  Click the Star icon or right-click any config to pin it to your Favorites list.
                </p>
              </div>
            ) : (
              renderProfileRows(favoriteProfiles, true)
            ))}

          {configViewMode === 'manual' &&
            (manualProfiles.length === 0 ? (
              <div className="py-14 flex flex-col items-center justify-center text-center modern-surface rounded-2xl">
                <Server className="w-7 h-7 text-zinc-500 mb-2" />
                <p className="text-xs font-semibold text-white">No Custom Configs</p>
                <p className="text-[10px] text-zinc-400 font-normal mt-0.5 max-w-xs mb-3">
                  Import single share links or build custom configs manually.
                </p>
                <button
                  onClick={profileActions.onOpenCreateCustom}
                  className="px-3.5 py-1.5 rounded-xl bg-white text-black text-xs font-semibold hover:bg-slate-200 flex items-center space-x-1"
                >
                  <Plus className="w-3 h-3" />
                  <span>Custom Builder</span>
                </button>
              </div>
            ) : (
              renderProfileRows(manualProfiles, false)
            ))}

          {configViewMode === 'all' &&
            (filteredProfiles.length === 0 ? (
              <div className="py-16 flex flex-col items-center justify-center text-center modern-surface rounded-2xl">
                <Server className="w-7 h-7 text-zinc-500 mb-2" />
                <p className="text-xs font-semibold text-white">No Configs</p>
                <p className="text-[10px] text-zinc-400 font-normal mt-0.5 max-w-xs">
                  Click "Add" or Custom Builder above to import Xray, WireGuard, or Hysteria2 nodes.
                </p>
              </div>
            ) : (
              renderProfileRows(filteredProfiles, true)
            ))}
        </div>

        {/* Portal Floating Right-Click Context Menu */}
        {contextMenu && contextMenuProfile && (
          <ProfileContextMenu
            profile={contextMenuProfile}
            x={contextMenu.x}
            y={contextMenu.y}
            isActiveRunning={connected && activeProfileId === contextMenuProfile.id}
            canMoveUp={draggableEnabled && contextMenuIdx > 0}
            canMoveDown={
              draggableEnabled && contextMenuIdx >= 0 && contextMenuIdx < visibleIds.length - 1
            }
            onClose={handleCloseContextMenu}
            onConnectToggle={profileActions.onConnectProfile}
            onToggleFavorite={(prof) => profileActions.onToggleFavorite(prof)}
            onPing={(id) => profileActions.onPing(id)}
            onEdit={(prof) => profileActions.onOpenEditModal(prof)}
            onCopyLink={(prof) => profileActions.onCopyLink(prof)}
            onDuplicate={(prof) => profileActions.onDuplicate(prof)}
            onMoveStep={(id, dir) => profileActions.onMoveProfileStep(id, dir, visibleIds)}
            onDelete={(id) => profileActions.onDeleteProfile(id)}
          />
        )}
      </div>
    );
  }
);

ConfigsTab.displayName = 'ConfigsTab';
