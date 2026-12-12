import type React from 'react';
import { useState, useRef, useCallback } from 'react';
import { AppService } from '../../bindings/changeme';
import type { Subscription } from '../../bindings/changeme/internal/storage/models';
import { toast } from '../components/ui/Toaster';
import { loading } from '../components/ui/LoadingOverlay';
import { confirmDialog } from '../components/ui/ConfirmModal';

interface UseSubscriptionsOptions {
  subscriptionsRef: React.MutableRefObject<Subscription[]>;
  refreshData: () => Promise<Subscription[]>;
}

/**
 * Manages subscription startup auto-sync, adding, refreshing, and deleting.
 */
export function useSubscriptions({ subscriptionsRef, refreshData }: UseSubscriptionsOptions) {
  const [updatingSubs, setUpdatingSubs] = useState<boolean>(false);
  const [updatingSubId, setUpdatingSubId] = useState<string | null>(null);

  const updatingSubsRef = useRef(updatingSubs);
  updatingSubsRef.current = updatingSubs;
  const updatingSubIdRef = useRef(updatingSubId);
  updatingSubIdRef.current = updatingSubId;
  const hasAutoUpdatedSubs = useRef(false);

  const scheduleStartupSubscriptionSync = useCallback(
    (initialSubs: Subscription[]): number | null => {
      if (hasAutoUpdatedSubs.current || initialSubs.length === 0) return null;
      return window.setTimeout(async () => {
        if (hasAutoUpdatedSubs.current || updatingSubsRef.current) return;
        hasAutoUpdatedSubs.current = true;
        try {
          toast.info(
            'Updating Subscriptions',
            `Auto-syncing ${initialSubs.length} subscription(s)...`
          );
          const count = await AppService.UpdateAllSubscriptions();
          await refreshData();
          toast.success(
            'Subscriptions Updated',
            `Successfully updated ${count} subscription(s).`
          );
        } catch (err: any) {
          console.error('Auto subscription update failed:', err);
        }
      }, 4500);
    },
    [refreshData]
  );

  const handleAddSubscription = useCallback(
    async (name: string, url: string, secretKey?: string) => {
      loading.show({
        title: 'Syncing Subscription',
        message: 'Fetching and decrypting remote nodes...',
        successTitle: 'Subscription Sync',
        successHighlight: 'Successful',
        successMessage: 'All subscription nodes updated and ready.',
        variant: 'sync',
      });
      try {
        await AppService.AddSubscriptionWithKey(
          name.trim() || 'Subscription',
          url.trim(),
          (secretKey || '').trim()
        );
        await refreshData();
        await new Promise((r) => setTimeout(r, 600));
        loading.hide();
      } catch (err) {
        loading.hide();
        throw err;
      }
    },
    [refreshData]
  );

  const handleUpdateAllSubscriptions = useCallback(async () => {
    const subs = subscriptionsRef.current;
    if (updatingSubsRef.current || subs.length === 0) return;
    updatingSubsRef.current = true;
    setUpdatingSubs(true);
    toast.info('Updating Subscriptions', `Syncing ${subs.length} subscription(s)...`);
    try {
      const count = await AppService.UpdateAllSubscriptions();
      await refreshData();
      toast.success('Subscriptions Updated', `Successfully updated ${count} subscription(s).`);
    } catch (err: any) {
      toast.error('Subscription Update Failed', err?.message || 'Could not update subscriptions');
    } finally {
      updatingSubsRef.current = false;
      setUpdatingSubs(false);
    }
  }, [refreshData, subscriptionsRef]);

  const handleUpdateSingleSubscription = useCallback(
    async (sub: Subscription, e?: React.MouseEvent) => {
      if (e) e.stopPropagation();
      if (updatingSubIdRef.current) return;
      updatingSubIdRef.current = sub.id;
      setUpdatingSubId(sub.id);
      toast.info('Updating Subscription', `Syncing "${sub.name}"...`);
      try {
        await AppService.UpdateSubscription(sub.id);
        await refreshData();
        toast.success('Subscription Updated', `"${sub.name}" updated successfully.`);
      } catch (err: any) {
        toast.error('Update Failed', err?.message || 'Failed to update subscription');
      } finally {
        updatingSubIdRef.current = null;
        setUpdatingSubId(null);
      }
    },
    [refreshData]
  );

  const handleDeleteSubscription = useCallback(
    async (sub: Subscription, e?: React.MouseEvent) => {
      if (e) e.stopPropagation();
      const ok = await confirmDialog.ask({
        title: 'Delete Subscription',
        message: `Are you sure you want to delete "${sub.name}" and all of its ${sub.profileCount || 0} nodes?`,
        confirmText: 'Delete',
        cancelText: 'Cancel',
        isDestructive: true,
        icon: 'trash',
      });
      if (!ok) return;
      try {
        await AppService.DeleteSubscription(sub.id);
        await refreshData();
        toast.success('Subscription Deleted', `Removed "${sub.name}".`);
      } catch (err: any) {
        toast.error('Delete Failed', err?.message || 'Failed to delete subscription');
      }
    },
    [refreshData]
  );

  return {
    updatingSubs,
    updatingSubId,
    scheduleStartupSubscriptionSync,
    handleAddSubscription,
    handleUpdateAllSubscriptions,
    handleUpdateSingleSubscription,
    handleDeleteSubscription,
  };
}

