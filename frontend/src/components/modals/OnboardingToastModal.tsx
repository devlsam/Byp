import React, { useCallback, useEffect, useState } from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import { AppService } from '../../../bindings/changeme';
import { Sparkles, TelegramIcon, X } from '../../icons';
import { openExternalUrl } from '../../utils/platform';

const ONBOARDING_DONE_KEY = 'byp_first_run_onboarding_done';
const TELEGRAM_URL = 'https://t.me/bypclient';

interface OnboardingToastModalProps {
  onSyncState?: () => Promise<unknown>;
}

type OnboardingStep = 'hidden' | 'telegram' | 'feedback';

/**
 * Compact, non-dimming, one-time sequential 2-step onboarding card on first app launch:
 * Step 1 invites joining @bypclient on Telegram; Step 2 encourages anonymous telemetry/feedback.
 */
export const OnboardingToastModal: React.FC<OnboardingToastModalProps> = React.memo(
  ({ onSyncState }) => {
    const [step, setStep] = useState<OnboardingStep>('hidden');
    const [busy, setBusy] = useState<boolean>(false);

    useEffect(() => {
      try {
        if (localStorage.getItem(ONBOARDING_DONE_KEY) === '1') {
          return;
        }
      } catch {
        return;
      }

      const timer = window.setTimeout(() => {
        setStep('telegram');
      }, 450);

      return () => window.clearTimeout(timer);
    }, []);

    const finishOnboarding = useCallback(() => {
      try {
        localStorage.setItem(ONBOARDING_DONE_KEY, '1');
      } catch {
        // Ignore storage restrictions
      }
      setStep('hidden');
    }, []);

    const handleAdvanceToFeedback = useCallback(() => {
      setStep('feedback');
    }, []);

    const handleJoinTelegram = useCallback(() => {
      openExternalUrl(TELEGRAM_URL);
      setStep('feedback');
    }, []);

    const handleKeepFeedbackOn = useCallback(async () => {
      if (busy) return;
      setBusy(true);
      try {
        await AppService.SetAnalyticsEnabled(true);
        await onSyncState?.();
      } catch {
        // Non-fatal: still complete onboarding cleanly
      } finally {
        setBusy(false);
        finishOnboarding();
      }
    }, [busy, finishOnboarding, onSyncState]);

    const handleDeclineFeedback = useCallback(() => {
      if (busy) return;
      finishOnboarding();
    }, [busy, finishOnboarding]);

    return (
      <div className="fixed bottom-4 right-4 z-50 w-[308px] max-w-[calc(100vw-2rem)] pointer-events-none select-none">
        <AnimatePresence mode="wait">
          {step === 'telegram' && (
            <motion.div
              key="onboarding-telegram"
              initial={{ opacity: 0, y: 12, scale: 0.97 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 8, scale: 0.97 }}
              transition={{ duration: 0.18, ease: 'easeOut' }}
              className="pointer-events-auto rounded-2xl bg-[#15171e]/95 border border-white/15 shadow-[0_18px_48px_rgba(0,0,0,0.75)] p-3.5 space-y-2.5"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="flex items-center gap-2 min-w-0">
                  <div className="w-7 h-7 rounded-xl bg-sky-500/15 border border-sky-400/30 text-sky-300 flex items-center justify-center shrink-0">
                    <TelegramIcon className="w-3.5 h-3.5" />
                  </div>
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="text-xs font-bold text-white tracking-tight truncate">
                        Join Our Telegram
                      </span>
                      <span className="text-[9px] font-mono text-zinc-400 px-1.5 py-[1px] rounded bg-white/[0.06] border border-white/10 shrink-0">
                        1 / 2
                      </span>
                    </div>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={handleAdvanceToFeedback}
                  aria-label="Next"
                  className="text-zinc-500 hover:text-white transition-colors p-1 rounded-lg hover:bg-white/10 cursor-pointer shrink-0"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              </div>

              <p className="text-[11px] text-zinc-300 leading-relaxed">
                Stay updated with new releases, Ghost Lane driver updates, speed tips, and direct community support.
              </p>

              <div className="flex items-center justify-end gap-1.5 pt-0.5">
                <button
                  type="button"
                  onClick={handleAdvanceToFeedback}
                  className="text-[10.5px] text-zinc-400 hover:text-zinc-200 px-2.5 py-1.5 rounded-xl cursor-pointer transition-colors"
                >
                  Later
                </button>
                <button
                  type="button"
                  onClick={handleJoinTelegram}
                  className="bg-sky-400 hover:bg-sky-300 text-black text-[11px] font-semibold px-3 py-1.5 rounded-xl cursor-pointer inline-flex items-center gap-1.5 shadow-sm transition-colors"
                >
                  <TelegramIcon className="w-3.5 h-3.5" />
                  <span>Join @bypclient</span>
                </button>
              </div>
            </motion.div>
          )}

          {step === 'feedback' && (
            <motion.div
              key="onboarding-feedback"
              initial={{ opacity: 0, y: 12, scale: 0.97 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 8, scale: 0.97 }}
              transition={{ duration: 0.18, ease: 'easeOut' }}
              className="pointer-events-auto rounded-2xl bg-[#15171e]/95 border border-white/15 shadow-[0_18px_48px_rgba(0,0,0,0.75)] p-3.5 space-y-2.5"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="flex items-center gap-2 min-w-0">
                  <div className="w-7 h-7 rounded-xl bg-white/10 border border-white/15 text-white flex items-center justify-center shrink-0">
                    <Sparkles className="w-3.5 h-3.5" />
                  </div>
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="text-xs font-bold text-white tracking-tight truncate">
                        Help Improve BYP
                      </span>
                      <span className="text-[9px] font-mono text-zinc-400 px-1.5 py-[1px] rounded bg-white/[0.06] border border-white/10 shrink-0">
                        2 / 2
                      </span>
                    </div>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={handleDeclineFeedback}
                  aria-label="Close"
                  className="text-zinc-500 hover:text-white transition-colors p-1 rounded-lg hover:bg-white/10 cursor-pointer shrink-0"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              </div>

              <p className="text-[11px] text-zinc-300 leading-relaxed">
                Keep anonymous crash & performance feedback on so we can fix TUN issues faster and improve speed. Zero IPs, configs, or browsing data are ever collected.
              </p>

              <div className="flex items-center justify-end gap-1.5 pt-0.5">
                <button
                  type="button"
                  disabled={busy}
                  onClick={handleDeclineFeedback}
                  className="text-[10.5px] text-zinc-400 hover:text-zinc-200 px-2.5 py-1.5 rounded-xl cursor-pointer transition-colors disabled:opacity-50"
                >
                  No thanks
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={handleKeepFeedbackOn}
                  className="bg-white hover:bg-zinc-200 text-black text-[11px] font-semibold px-3 py-1.5 rounded-xl cursor-pointer shadow-sm transition-colors disabled:opacity-60"
                >
                  {busy ? 'Enabling...' : 'Keep Feedback On'}
                </button>
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    );
  }
);

OnboardingToastModal.displayName = 'OnboardingToastModal';

