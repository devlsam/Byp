import React, {
  useState,
  useEffect,
  useMemo,
  useRef,
  useCallback,
  startTransition,
} from 'react';
import type { Profile, Settings } from '../bindings/changeme/internal/storage/models';
import { AppService } from '../bindings/changeme';
import type { AppTab } from './types';

import { Toaster } from './components/ui/Toaster';
import { LoadingOverlay } from './components/ui/LoadingOverlay';
import { ConfirmModal } from './components/ui/ConfirmModal';

import { Sidebar } from './components/layout/Sidebar';
import { TitleBar } from './components/layout/TitleBar';
import { ConnectTab } from './components/tabs/ConnectTab';
import {
  ConfigsTab,
  type ConfigProfileActions,
  type ConfigSubscriptionActions,
} from './components/tabs/ConfigsTab';
import { SplitTab } from './components/tabs/SplitTab';
import { TunSettingsTab } from './components/tabs/TunSettingsTab';
import { SocksTab } from './components/tabs/SocksTab';
import { PluginsTab } from './components/tabs/PluginsTab';
import { SettingsTab } from './components/tabs/SettingsTab';

import { SubscriptionModal } from './components/modals/SubscriptionModal';
import { ImportModal } from './components/modals/ImportModal';
import { ConfigEditModal } from './components/modals/ConfigEditModal';
import { RunningAppsModal } from './components/modals/RunningAppsModal';
import { UpdatePromptModal } from './components/modals/UpdatePromptModal';
import { OnboardingToastModal } from './components/modals/OnboardingToastModal';

import { useAppCore } from './hooks/useAppCore';
import { useSplitTunnel } from './hooks/useSplitTunnel';
import { useProfiles } from './hooks/useProfiles';
import { useSubscriptions } from './hooks/useSubscriptions';
import { useAppUpdater } from './hooks/useAppUpdater';

interface KeepAlivePaneProps {
  isActive: boolean;
  children: React.ReactNode;
}

/**
 * Keeps visited tab DOM & Blink LayoutTree mounted off-layer with strict
 * containment, inert isolation when inactive, and GPU-only enter/exit animations.
 */
const KeepAlivePane = React.memo<KeepAlivePaneProps>(
  ({ isActive, children }) => {
    const paneRef = useRef<HTMLDivElement>(null);

    React.useLayoutEffect(() => {
      const el = paneRef.current;
      if (el) {
        el.inert = !isActive;
      }
    }, [isActive]);

    return (
      <div
        ref={paneRef}
        className={isActive ? 'tab-pane tab-pane-active' : 'tab-pane tab-pane-inactive'}
        aria-hidden={!isActive}
      >
        {children}
      </div>
    );
  },
  (prev, next) => !prev.isActive && !next.isActive
);
KeepAlivePane.displayName = 'KeepAlivePane';

const PREWARM_TABS: AppTab[] = [
  'configs',
  'split',
  'tun_settings',
  'socks',
  'plugins',
  'app_settings',
];

const KEYBOARD_TAB_MAP: Record<string, AppTab> = {
  '1': 'connect',
  '2': 'configs',
  '3': 'split',
  '4': 'socks',
  '5': 'tun_settings',
  '6': 'plugins',
  '7': 'app_settings',
};

/**
 * Main application coordinator component.
 * Composes domain hooks, keeps visited tabs alive, and orchestrates modal overlays.
 */
export default function App() {
  const [selectedTab, setSelectedTab] = useState<AppTab>('connect');
  const [visitedTabs, setVisitedTabs] = useState<Record<AppTab, boolean>>({
    connect: true,
    configs: false,
    split: false,
    tun_settings: false,
    socks: false,
    plugins: false,
    app_settings: false,
  });

  const [showSubModal, setShowSubModal] = useState(false);
  const [importModalState, setImportModalState] = useState<{ initialText: string } | null>(null);
  const [editModalState, setEditModalState] = useState<{ profile: Profile | null } | null>(null);
  const [showRunningAppsModal, setShowRunningAppsModal] = useState(false);
  const [isWide, setIsWide] = useState(() =>
    typeof window !== 'undefined' ? window.innerWidth >= 700 : true
  );
  const [isTogglingWide, setIsTogglingWide] = useState(false);
  const togglingWideRef = useRef(false);

  const syncSplitRef = useRef<(s: Settings) => void>();
  const settlePingRef = useRef<(id: string) => void>();

  const core = useAppCore({
    onSyncSplitFromSettings: (s) => syncSplitRef.current?.(s),
    onProfilePingSettled: (id) => settlePingRef.current?.(id),
  });

  const split = useSplitTunnel({
    settingsRef: core.settingsRef,
    updateSettings: core.updateSettings,
  });
  syncSplitRef.current = split.syncSplitFromSettings;

  const handleOpenImportWithText = useCallback((initialText: string) => {
    setImportModalState({ initialText });
  }, []);

  const profilesState = useProfiles({
    profiles: core.profiles,
    setProfiles: core.setProfiles,
    profilesRef: core.profilesRef,
    selectedProfileIdRef: core.selectedProfileIdRef,
    setSelectedProfileId: core.setSelectedProfileId,
    refreshData: core.refreshData,
    onOpenImportWithText: handleOpenImportWithText,
  });
  settlePingRef.current = profilesState.settleProfilePing;

  const subsState = useSubscriptions({
    subscriptionsRef: core.subscriptionsRef,
    refreshData: core.refreshData,
  });

  const updater = useAppUpdater();

  // Initial load & deferred background subscription sync
  useEffect(() => {
    let subAutoUpdateTimer: number | null = null;
    core.refreshData().then((initialSubs) => {
      subAutoUpdateTimer = subsState.scheduleStartupSubscriptionSync(initialSubs);
    });
    return () => {
      if (subAutoUpdateTimer !== null) clearTimeout(subAutoUpdateTimer);
    };
  }, [core.refreshData, subsState.scheduleStartupSubscriptionSync]);

  const handleSelectTab = useCallback((tab: AppTab) => {
    setSelectedTab(tab);
    setVisitedTabs((prev) => (prev[tab] ? prev : { ...prev, [tab]: true }));
  }, []);

  // Staggered idle pre-warming mounts inactive tabs after first paint so tab switches feel instant
  useEffect(() => {
    let cancelled = false;
    let idx = 0;
    let timerId: number | null = null;
    let idleId: number | null = null;
    const ric = (window as any).requestIdleCallback as
      | ((cb: () => void, opts?: { timeout: number }) => number)
      | undefined;
    const cic = (window as any).cancelIdleCallback as ((id: number) => void) | undefined;

    const scheduleNext = (delayMs: number) => {
      if (cancelled || idx >= PREWARM_TABS.length) return;
      timerId = window.setTimeout(() => {
        timerId = null;
        if (cancelled || idx >= PREWARM_TABS.length) return;

        const mountOne = () => {
          if (cancelled || idx >= PREWARM_TABS.length) return;
          const nextTab = PREWARM_TABS[idx++];
          startTransition(() => {
            setVisitedTabs((prev) => (prev[nextTab] ? prev : { ...prev, [nextTab]: true }));
          });
          scheduleNext(110);
        };

        if (ric) {
          idleId = ric(
            () => {
              idleId = null;
              mountOne();
            },
            { timeout: 250 }
          );
        } else {
          mountOne();
        }
      }, delayMs);
    };

    scheduleNext(140);

    return () => {
      cancelled = true;
      if (timerId !== null) clearTimeout(timerId);
      if (idleId !== null && cic) cic(idleId);
    };
  }, []);

  // Keyboard navigation shortcuts [1]..[7]
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (['INPUT', 'TEXTAREA'].includes((e.target as HTMLElement)?.tagName)) return;
      const targetTab = KEYBOARD_TAB_MAP[e.key];
      if (targetTab) handleSelectTab(targetTab);
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [handleSelectTab]);

  // Keep Compact vs Landscape window mode synced with native Go state & viewport width
  useEffect(() => {
    AppService.GetWindowExpanded()
      .then((expanded) => setIsWide(Boolean(expanded)))
      .catch(() => {});

    const handleResize = () => {
      const wide = window.innerWidth >= 700;
      setIsWide((prev) => (prev === wide ? prev : wide));
    };
    window.addEventListener('resize', handleResize);
    return () => window.removeEventListener('resize', handleResize);
  }, []);

  const handleToggleWide = useCallback(async () => {
    if (togglingWideRef.current) return;
    togglingWideRef.current = true;
    setIsTogglingWide(true);
    try {
      const next = await AppService.SetWindowExpanded(!isWide);
      setIsWide(Boolean(next));
    } catch {
      // Non-fatal: keep current window state if native call failed.
    } finally {
      togglingWideRef.current = false;
      setIsTogglingWide(false);
    }
  }, [isWide]);

  const handleOpenSubModal = useCallback(() => setShowSubModal(true), []);
  const handleOpenRunningApps = useCallback(() => setShowRunningAppsModal(true), []);
  const handleOpenCreateCustom = useCallback(() => setEditModalState({ profile: null }), []);
  const handleOpenPlugins = useCallback(() => handleSelectTab('plugins'), [handleSelectTab]);
  const handleOpenEditModal = useCallback((p: Profile, e?: React.MouseEvent) => {
    if (e) e.stopPropagation();
    setEditModalState({ profile: p });
  }, []);

  const configProfileActions = useMemo<ConfigProfileActions>(
    () => ({
      setSelectedProfileId: core.handleSelectConfigProfile,
      onConnectProfile: core.handleConnectProfile,
      onPing: profilesState.handlePing,
      onPingAll: profilesState.handlePingAll,
      onDeleteProfile: profilesState.handleDeleteProfile,
      onClearAllProfiles: profilesState.handleClearAllProfiles,
      onOpenEditModal: handleOpenEditModal,
      onImportClipboardDirect: profilesState.handleImportClipboardDirect,
      onOpenCreateCustom: handleOpenCreateCustom,
      onCopyLink: profilesState.handleCopyProfileLink,
      onDuplicate: profilesState.handleDuplicateProfile,
      onToggleFavorite: profilesState.handleToggleFavorite,
      onReorderProfile: profilesState.handleReorderProfile,
      onMoveProfileStep: profilesState.handleMoveProfileStep,
    }),
    [
      core.handleSelectConfigProfile,
      core.handleConnectProfile,
      profilesState.handlePing,
      profilesState.handlePingAll,
      profilesState.handleDeleteProfile,
      profilesState.handleClearAllProfiles,
      handleOpenEditModal,
      profilesState.handleImportClipboardDirect,
      handleOpenCreateCustom,
      profilesState.handleCopyProfileLink,
      profilesState.handleDuplicateProfile,
      profilesState.handleToggleFavorite,
      profilesState.handleReorderProfile,
      profilesState.handleMoveProfileStep,
    ]
  );

  const configSubActions = useMemo<ConfigSubscriptionActions>(
    () => ({
      onOpenSubModal: handleOpenSubModal,
      onUpdateSingleSubscription: subsState.handleUpdateSingleSubscription,
      onDeleteSubscription: subsState.handleDeleteSubscription,
      onUpdateAllSubscriptions: subsState.handleUpdateAllSubscriptions,
    }),
    [
      handleOpenSubModal,
      subsState.handleUpdateSingleSubscription,
      subsState.handleDeleteSubscription,
      subsState.handleUpdateAllSubscriptions,
    ]
  );

  const activeProfile = useMemo(() => {
    const targetId = core.connected ? core.activeProfileId : core.selectedProfileId;
    return core.profiles.find((p) => p.id === targetId) || core.profiles[0];
  }, [core.connected, core.activeProfileId, core.selectedProfileId, core.profiles]);

  return (
    <div className="flex h-screen w-screen bg-[#111216] text-white overflow-hidden font-sans select-none antialiased">
      <Sidebar
        selectedTab={selectedTab}
        setSelectedTab={handleSelectTab}
        connected={core.connected}
        isWide={isWide}
        appVersion={updater.appVersion}
      />

      <div className="flex-1 flex flex-col h-full min-w-0 overflow-hidden bg-[#111216] relative">
        <TitleBar isWide={isWide} onToggleWide={handleToggleWide} isToggling={isTogglingWide} />

        <main className="flex-1 flex flex-col bg-[#111216] overflow-hidden min-w-0 relative">
          {visitedTabs.connect && (
            <KeepAlivePane isActive={selectedTab === 'connect'}>
              <ConnectTab
                connected={core.connected}
                connectedAt={core.connectedAt}
                isActive={selectedTab === 'connect'}
                isWide={isWide}
                mode={core.mode}
                activeProfile={activeProfile}
                profiles={core.profiles}
                selectedProfileId={core.selectedProfileId}
                upstreamHost={core.settings.upstreamHost}
                upstreamPort={core.settings.upstreamPort}
                onToggleConnect={core.handleToggleConnect}
                onModeChange={core.handleModeChange}
                onSelectTab={handleSelectTab}
                onPing={profilesState.handlePing}
                pingingMap={profilesState.pingingMap}
                onSelectProfile={core.handleSelectQuickProfile}
                connectionPing={core.connectionPing}
                connectionPingHost={core.connectionPingHost}
                pingingConnection={core.pingingConnection}
                onPingConnection={core.handlePingConnection}
              />
            </KeepAlivePane>
          )}

          {visitedTabs.configs && (
            <KeepAlivePane isActive={selectedTab === 'configs'}>
              <ConfigsTab
                configViewMode={profilesState.configViewMode}
                setConfigViewMode={profilesState.setConfigViewMode}
                profiles={core.profiles}
                subscriptions={core.subscriptions}
                favoriteProfiles={profilesState.favoriteProfiles}
                manualProfiles={profilesState.manualProfiles}
                filteredProfiles={profilesState.filteredProfiles}
                searchQuery={profilesState.searchQuery}
                setSearchQuery={profilesState.setSearchQuery}
                protocolFilter={profilesState.protocolFilter}
                setProtocolFilter={profilesState.setProtocolFilter}
                sortByPing={profilesState.sortByPing}
                setSortByPing={profilesState.setSortByPing}
                availableProtocols={profilesState.availableProtocols}
                updatingSubs={subsState.updatingSubs}
                updatingSubId={subsState.updatingSubId}
                pingingMap={profilesState.pingingMap}
                pingingAll={profilesState.pingingAll}
                connected={core.connected}
                activeProfileId={core.activeProfileId}
                selectedProfileId={core.selectedProfileId}
                profileActions={configProfileActions}
                subActions={configSubActions}
              />
            </KeepAlivePane>
          )}

          {visitedTabs.split && (
            <KeepAlivePane isActive={selectedTab === 'split'}>
              <SplitTab
                settings={core.settings}
                systemGateway={split.systemGateway}
                appRoutes={split.appRoutes}
                mode={core.mode}
                activeTunBackend={core.activeTunBackend}
                isActive={selectedTab === 'split'}
                onSwitchToTun={core.handleSwitchToTun}
                onOpenPlugins={handleOpenPlugins}
                applyVisualRouting={split.applyVisualRouting}
                onSelectExe={split.handleSelectExe}
                onOpenRunningApps={handleOpenRunningApps}
                onAddPreset={split.handleAddPreset}
                onClearAllApps={split.handleClearAllApps}
              />
            </KeepAlivePane>
          )}

          {visitedTabs.tun_settings && (
            <KeepAlivePane isActive={selectedTab === 'tun_settings'}>
              <TunSettingsTab
                settings={core.settings}
                connected={core.connected}
                mode={core.mode}
                activeTunBackend={core.activeTunBackend}
                isActive={selectedTab === 'tun_settings'}
                onSwitchToTun={core.handleSwitchToTun}
                onUpdateSettings={core.updateSettings}
              />
            </KeepAlivePane>
          )}

          {visitedTabs.socks && (
            <KeepAlivePane isActive={selectedTab === 'socks'}>
              <SocksTab
                mode={core.mode}
                connected={core.connected}
                settings={core.settings}
                onUpdateSettings={core.updateSettings}
                onModeChange={core.handleModeChange}
                onResetNetwork={core.handleResetNetwork}
              />
            </KeepAlivePane>
          )}

          {visitedTabs.plugins && (
            <KeepAlivePane isActive={selectedTab === 'plugins'}>
              <PluginsTab
                connected={core.connected}
                mode={core.mode}
                activeTunBackend={core.activeTunBackend}
                isActive={selectedTab === 'plugins'}
                onSyncState={core.refreshData}
              />
            </KeepAlivePane>
          )}

          {visitedTabs.app_settings && (
            <KeepAlivePane isActive={selectedTab === 'app_settings'}>
              <SettingsTab
                settings={core.settings}
                onUpdateSettings={core.updateSettings}
                onSyncState={core.refreshData}
                updater={updater}
              />
            </KeepAlivePane>
          )}
        </main>
      </div>

      {/* Dialogs and Overlays */}
      {showSubModal && (
        <SubscriptionModal
          onClose={() => setShowSubModal(false)}
          subscriptions={core.subscriptions}
          onAddSubscription={subsState.handleAddSubscription}
          onDeleteSubscription={subsState.handleDeleteSubscription}
        />
      )}

      {importModalState !== null && (
        <ImportModal
          initialText={importModalState.initialText}
          onClose={() => setImportModalState(null)}
          onImportText={profilesState.handleImportManualText}
          onOpenCreateCustom={handleOpenCreateCustom}
        />
      )}

      {editModalState !== null && (
        <ConfigEditModal
          key={editModalState.profile?.id ?? 'new'}
          profile={editModalState.profile}
          allProfiles={core.profiles}
          onClose={() => setEditModalState(null)}
          onSaveProfile={profilesState.handleSaveProfile}
        />
      )}

      {showRunningAppsModal && (
        <RunningAppsModal
          onClose={() => setShowRunningAppsModal(false)}
          settings={core.settings}
          onAddRunningApp={split.handleAddRunningApp}
        />
      )}

      <UpdatePromptModal
        show={updater.showUpdateModal}
        updateInfo={updater.availableUpdate}
        onClose={updater.closeUpdateModal}
        onUpdateNow={updater.downloadUpdate}
      />

      <OnboardingToastModal onSyncState={core.refreshData} />

      <Toaster />
      <LoadingOverlay />
      <ConfirmModal />
    </div>
  );
}
