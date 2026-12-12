import type React from 'react';
import { useState, useMemo, useCallback } from 'react';
import { AppService } from '../../bindings/changeme';
import type { Profile, Subscription } from '../../bindings/changeme/internal/storage/models';
import { toast } from '../components/ui/Toaster';
import { loading } from '../components/ui/LoadingOverlay';
import { confirmDialog } from '../components/ui/ConfirmModal';
import { readClipboardText, copyText } from '../utils/platform';
import { formatDisplayName } from '../utils/profileParser';

interface UseProfilesOptions {
  profiles: Profile[];
  setProfiles: React.Dispatch<React.SetStateAction<Profile[]>>;
  profilesRef: React.MutableRefObject<Profile[]>;
  selectedProfileIdRef: React.MutableRefObject<string>;
  setSelectedProfileId: React.Dispatch<React.SetStateAction<string>>;
  refreshData: () => Promise<Subscription[]>;
  onOpenImportWithText: (text: string) => void;
}

const PROXY_PAYLOAD_RE =
  /vless:\/\/|vmess:\/\/|trojan:\/\/|ss:\/\/|hysteria2?:\/\/|hy2:\/\/|wireguard:\/\/|wg:\/\/|socks5?:\/\/|https?:\/\/[^/\s]+:[^/\s@]+@/i;

/**
 * Manages profile search/filtering, ping tests, clipboard/manual import,
 * favorites, drag-reorder, link export, and profile CRUD.
 */
export function useProfiles({
  profiles,
  setProfiles,
  profilesRef,
  selectedProfileIdRef,
  setSelectedProfileId,
  refreshData,
  onOpenImportWithText,
}: UseProfilesOptions) {
  const [searchQuery, setSearchQuery] = useState<string>('');
  const [protocolFilter, setProtocolFilter] = useState<string>('all');
  const [sortByPing, setSortByPing] = useState<boolean>(false);
  const [configViewMode, setConfigViewMode] = useState<'all' | 'favorites' | 'subs' | 'manual'>('all');
  const [pingingMap, setPingingMap] = useState<Record<string, boolean>>({});
  const [pingingAll, setPingingAll] = useState<boolean>(false);

  const settleProfilePing = useCallback((id: string) => {
    setPingingMap((prev) => (prev[id] ? { ...prev, [id]: false } : prev));
  }, []);

  const runImportWithOverlay = useCallback(
    async (rawText: string, message: string) => {
      const startTime = Date.now();
      loading.show({
        title: 'Importing Configurations',
        message,
        variant: 'terminal',
        timeout: 6500,
      });
      try {
        await AppService.ImportFromClipboard(rawText.trim());
        await refreshData();
        const elapsed = Date.now() - startTime;
        const remaining = Math.max(0, 5000 - elapsed);
        if (remaining > 0) {
          await new Promise((r) => setTimeout(r, remaining));
        }
        loading.hide();
      } catch (err) {
        loading.hide();
        throw err;
      }
    },
    [refreshData]
  );

  const handleImportManualText = useCallback(
    (rawText: string) => runImportWithOverlay(rawText, 'Parsing and validating nodes...'),
    [runImportWithOverlay]
  );

  const handleImportClipboardDirect = useCallback(async () => {
    try {
      const text = await readClipboardText();
      const trimmed = (text || '').trim();
      const isProxyPayload =
        PROXY_PAYLOAD_RE.test(trimmed) ||
        (trimmed.includes('[Interface]') && trimmed.includes('[Peer]')) ||
        (trimmed.startsWith('{') &&
          (trimmed.includes('"outbounds"') || trimmed.includes('"protocol"')));

      if (!trimmed || !isProxyPayload) {
        onOpenImportWithText(trimmed);
        return;
      }

      const lines = trimmed.split('\n').filter((l) => l.trim().length > 0);
      const firstLine = lines[0].trim();
      let previewTag = '';
      try {
        const hashIdx = firstLine.indexOf('#');
        if (hashIdx !== -1) {
          previewTag = decodeURIComponent(firstLine.slice(hashIdx + 1));
        }
      } catch {
        // Ignore malformed URI fragment
      }

      const nodeSummary = previewTag
        ? `"${previewTag}" ${lines.length > 1 ? `(+${lines.length - 1} more)` : ''}`
        : `${lines.length} configuration(s)`;

      const shouldImport = await confirmDialog.ask({
        title: 'Import from Clipboard',
        message: `Found ${nodeSummary} in your clipboard. Do you want to import this configuration now?`,
        confirmText: 'Import',
        cancelText: 'Edit / Manual',
        isDestructive: false,
        icon: 'question',
      });

      if (!shouldImport) {
        onOpenImportWithText(trimmed);
        return;
      }

      await runImportWithOverlay(trimmed, 'Parsing protocols and building proxy nodes...');
    } catch (err: any) {
      onOpenImportWithText('');
      toast.error('Import Failed', err?.message || 'Failed to parse configurations');
    }
  }, [onOpenImportWithText, runImportWithOverlay]);

  const handlePing = useCallback(
    async (id: string, e?: React.MouseEvent) => {
      if (e) e.stopPropagation();
      setPingingMap((prev) => ({ ...prev, [id]: true }));
      try {
        const ping = await AppService.PingProfile(id);
        if (typeof ping === 'number') {
          setProfiles((prev) => prev.map((p) => (p.id === id ? { ...p, ping } : p)));
        }
      } catch (err) {
        console.error('PingProfile error:', err);
      } finally {
        setPingingMap((prev) => ({ ...prev, [id]: false }));
      }
    },
    [setProfiles]
  );

  const handlePingAll = useCallback(async () => {
    if (profilesRef.current.length === 0) return;
    setPingingAll(true);
    try {
      const results = await AppService.PingAllProfiles();
      if (results) {
        setProfiles((prev) =>
          prev.map((p) => {
            const pingVal = results[p.id];
            return typeof pingVal === 'number' ? { ...p, ping: pingVal } : p;
          })
        );
      }
    } catch (err) {
      console.error(err);
    } finally {
      setPingingAll(false);
    }
  }, [profilesRef, setProfiles]);

  const handleSaveProfile = useCallback(
    async (updatedProfile: Profile, isNew: boolean) => {
      await AppService.UpdateProfile(updatedProfile);
      await refreshData();
      toast.success(
        isNew ? 'Configuration Created' : 'Configuration Updated',
        `"${updatedProfile.name}" (${updatedProfile.protocol.toUpperCase()}) saved successfully.`
      );
    },
    [refreshData]
  );

  const handleDeleteProfile = useCallback(
    async (id: string, e?: React.MouseEvent) => {
      if (e) e.stopPropagation();
      const target = profilesRef.current.find((p) => p.id === id);
      const ok = await confirmDialog.ask({
        title: 'Delete Configuration',
        message: `Are you sure you want to delete "${target?.name || 'this configuration'}"? This action cannot be undone.`,
        confirmText: 'Delete',
        cancelText: 'Cancel',
        isDestructive: true,
        icon: 'trash',
      });
      if (ok) {
        await AppService.DeleteProfile(id);
        if (selectedProfileIdRef.current === id) {
          selectedProfileIdRef.current = '';
          setSelectedProfileId('');
        }
        await refreshData();
      }
    },
    [profilesRef, refreshData, selectedProfileIdRef, setSelectedProfileId]
  );

  const handleClearAllProfiles = useCallback(async () => {
    const currentProfiles = profilesRef.current;
    if (currentProfiles.length === 0) return;
    const ok = await confirmDialog.ask({
      title: 'Delete All Configs',
      message: `Are you sure you want to remove all ${currentProfiles.length} configurations? This action cannot be undone.`,
      confirmText: 'Delete All',
      cancelText: 'Cancel',
      isDestructive: true,
      icon: 'trash',
    });
    if (ok) {
      await Promise.allSettled(currentProfiles.map((p) => AppService.DeleteProfile(p.id)));
      selectedProfileIdRef.current = '';
      setSelectedProfileId('');
      await refreshData();
    }
  }, [profilesRef, refreshData, selectedProfileIdRef, setSelectedProfileId]);

  const handleCopyProfileLink = useCallback(async (profile: Profile, e?: React.MouseEvent) => {
    if (e) e.stopPropagation();
    try {
      const link = await AppService.ExportProfileLink(profile.id);
      if (link && (await copyText(link))) {
        toast.success(
          'Link Copied',
          `Copied ${profile.protocol.toUpperCase()} share URI for "${profile.name}".`
        );
        return;
      }
    } catch {
      // Fallback to raw outboundJson or stored rawLink
    }
    const fallback = profile.rawLink || profile.outboundJson;
    if (fallback && (await copyText(fallback))) {
      toast.info(
        'JSON Copied',
        `"${profile.name}" exported as Xray JSON (URI export not supported for custom/chained nodes).`
      );
    } else {
      toast.error('Copy Failed', 'Could not copy profile to clipboard.');
    }
  }, []);

  const handleDuplicateProfile = useCallback(
    async (profile: Profile, e?: React.MouseEvent) => {
      if (e) e.stopPropagation();
      try {
        const copy = await AppService.DuplicateProfile(profile.id);
        await refreshData();
        toast.success('Profile Duplicated', `Created "${copy.name}".`);
      } catch (err: any) {
        toast.error('Duplicate Failed', err?.message || 'Could not duplicate profile');
      }
    },
    [refreshData]
  );

  const handleToggleFavorite = useCallback(
    async (profile: Profile, e?: React.MouseEvent) => {
      if (e) e.stopPropagation();
      const optimistic = !profile.favorite;
      setProfiles((prev) =>
        prev.map((p) => (p.id === profile.id ? { ...p, favorite: optimistic } : p))
      );
      try {
        const next = await AppService.ToggleProfileFavorite(profile.id);
        setProfiles((prev) =>
          prev.map((p) => (p.id === profile.id ? { ...p, favorite: next } : p))
        );
      } catch (err: any) {
        setProfiles((prev) =>
          prev.map((p) => (p.id === profile.id ? { ...p, favorite: profile.favorite } : p))
        );
        toast.error('Favorite Failed', err?.message || 'Could not update favorite status');
      }
    },
    [setProfiles]
  );

  const handleReorderProfile = useCallback(
    async (draggedId: string, targetId: string, position: 'above' | 'below') => {
      if (!draggedId || !targetId || draggedId === targetId) return;
      const current = profilesRef.current;
      const draggedIdx = current.findIndex((p) => p.id === draggedId);
      const targetIdx = current.findIndex((p) => p.id === targetId);
      if (draggedIdx < 0 || targetIdx < 0) return;

      const updated = [...current];
      const [moved] = updated.splice(draggedIdx, 1);
      const nextTargetIdx = updated.findIndex((p) => p.id === targetId);
      if (nextTargetIdx < 0) return;
      const insertAt = position === 'below' ? nextTargetIdx + 1 : nextTargetIdx;
      updated.splice(insertAt, 0, moved);

      setProfiles(updated);
      profilesRef.current = updated;

      try {
        await AppService.ReorderProfiles(updated.map((p) => p.id));
      } catch (err: any) {
        setProfiles(current);
        profilesRef.current = current;
        toast.error('Reorder Failed', err?.message || 'Could not save config order');
      }
    },
    [profilesRef, setProfiles]
  );

  const handleMoveProfileStep = useCallback(
    async (profileId: string, direction: 'up' | 'down', visibleIds: string[]) => {
      const idx = visibleIds.indexOf(profileId);
      if (idx < 0) return;
      const neighborIdx = direction === 'up' ? idx - 1 : idx + 1;
      if (neighborIdx < 0 || neighborIdx >= visibleIds.length) return;
      const neighborId = visibleIds[neighborIdx];
      await handleReorderProfile(profileId, neighborId, direction === 'up' ? 'above' : 'below');
    },
    [handleReorderProfile]
  );

  const availableProtocols = useMemo(() => {
    const set = new Set<string>();
    profiles.forEach((p) => {
      if (p.protocol) set.add(p.protocol.toLowerCase());
    });
    return Array.from(set).sort();
  }, [profiles]);

  const filteredProfiles = useMemo(() => {
    const q = searchQuery.toLowerCase();
    const list = profiles.filter((p) => {
      const matchesProto =
        protocolFilter === 'all' || p.protocol.toLowerCase() === protocolFilter;
      if (!matchesProto) return false;
      if (!q) return true;
      return (
        p.name.toLowerCase().includes(q) ||
        formatDisplayName(p.name).toLowerCase().includes(q) ||
        p.server.toLowerCase().includes(q) ||
        p.protocol.toLowerCase().includes(q)
      );
    });
    if (!sortByPing) return list;
    return [...list].sort((a, b) => {
      const pa = a.ping > 0 ? a.ping : Number.MAX_SAFE_INTEGER;
      const pb = b.ping > 0 ? b.ping : Number.MAX_SAFE_INTEGER;
      return pa - pb;
    });
  }, [profiles, searchQuery, protocolFilter, sortByPing]);

  const favoriteProfiles = useMemo(
    () => filteredProfiles.filter((p) => p.favorite),
    [filteredProfiles]
  );

  const manualProfiles = useMemo(
    () => filteredProfiles.filter((p) => !p.subscriptionId),
    [filteredProfiles]
  );

  return {
    searchQuery,
    setSearchQuery,
    protocolFilter,
    setProtocolFilter,
    sortByPing,
    setSortByPing,
    availableProtocols,
    configViewMode,
    setConfigViewMode,
    pingingMap,
    pingingAll,
    filteredProfiles,
    favoriteProfiles,
    manualProfiles,
    settleProfilePing,
    handleImportClipboardDirect,
    handleImportManualText,
    handlePing,
    handlePingAll,
    handleSaveProfile,
    handleDeleteProfile,
    handleClearAllProfiles,
    handleCopyProfileLink,
    handleDuplicateProfile,
    handleToggleFavorite,
    handleReorderProfile,
    handleMoveProfileStep,
  };
}

