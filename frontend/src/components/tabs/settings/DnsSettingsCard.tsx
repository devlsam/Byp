import React, { useEffect, useState } from 'react';
import { Check, Globe } from '../../../icons';
import { DNS_PRESETS } from '../../../constants/presets';
import type { Settings } from '../../../../bindings/changeme/internal/storage/models';
import type { DnsPreset } from '../../../types';
import { toast } from '../../ui/Toaster';

interface DnsSettingsCardProps {
  settings: Settings;
  onUpdateSettings: (
    patch: Partial<Settings>,
    opts?: { errorTitle?: string; silentError?: boolean }
  ) => Promise<boolean>;
}

/**
 * DNS resolver preset selector and custom IPv4 resolver editor.
 */
export const DnsSettingsCard: React.FC<DnsSettingsCardProps> = React.memo(
  ({ settings, onUpdateSettings }) => {
    const [dnsProvider, setDnsProvider] = useState<string>(settings.dnsProvider || 'cloudflare');
    const [primaryDns, setPrimaryDns] = useState<string>(settings.primaryDns || '1.1.1.1');
    const [secondaryDns, setSecondaryDns] = useState<string>(settings.secondaryDns || '1.0.0.1');

    useEffect(() => {
      setDnsProvider(settings.dnsProvider || 'cloudflare');
      setPrimaryDns(settings.primaryDns || '1.1.1.1');
      setSecondaryDns(settings.secondaryDns || '1.0.0.1');
    }, [settings.dnsProvider, settings.primaryDns, settings.secondaryDns]);

    const handleSelectDnsPreset = async (preset: DnsPreset) => {
      setDnsProvider(preset.id);
      if (preset.id === 'custom') return;

      setPrimaryDns(preset.primary);
      setSecondaryDns(preset.secondary);
      const ok = await onUpdateSettings(
        {
          dnsProvider: preset.id,
          primaryDns: preset.primary,
          secondaryDns: preset.secondary,
        },
        { errorTitle: 'Failed to save DNS' }
      );
      if (ok) {
        toast.success(
          'DNS Resolver Updated',
          `Using ${preset.name} (${preset.primary}${preset.secondary ? ' / ' + preset.secondary : ''})`
        );
      }
    };

    const handleSaveCustomDns = async () => {
      const p = primaryDns.trim();
      const s = secondaryDns.trim();
      if (!p) {
        toast.error('Invalid DNS', 'Primary DNS IP address is required.');
        return;
      }
      setDnsProvider('custom');
      const ok = await onUpdateSettings(
        {
          dnsProvider: 'custom',
          primaryDns: p,
          secondaryDns: s,
        },
        { errorTitle: 'Failed to save DNS' }
      );
      if (ok) {
        toast.success('Custom DNS Saved', `Primary: ${p}${s ? ' | Secondary: ' + s : ''}`);
      }
    };

    return (
      <div className="modern-surface rounded-2xl p-4 space-y-3 border border-white/10">
        <div className="flex items-center justify-between">
          <div className="flex items-center space-x-2">
            <Globe className="w-3.5 h-3.5 text-zinc-300" />
            <span className="text-xs font-semibold text-zinc-100">
              DNS Resolvers & Anti-Sanction
            </span>
          </div>
          <div className="flex items-center space-x-1.5 bg-white/5 px-2 py-0.5 rounded-lg border border-white/10">
            <div className="w-1.5 h-1.5 rounded-full bg-zinc-400" />
            <span className="text-[10px] font-mono text-zinc-300">{primaryDns || '1.1.1.1'}</span>
          </div>
        </div>

        <p className="text-[11px] text-zinc-400 font-normal leading-relaxed">
          Select an optimized resolver or enter custom addresses applied directly to the TUN virtual adapter.
        </p>

        {/* Presets Grid (2x3 Compact, 3x2 Landscape) */}
        <div className="grid grid-cols-2 md:grid-cols-3 gap-2">
          {DNS_PRESETS.map((p) => {
            const isSelected = dnsProvider === p.id;
            return (
              <button
                key={p.id}
                type="button"
                onClick={() => void handleSelectDnsPreset(p)}
                className={`contain-row text-left p-2.5 rounded-xl border cursor-pointer flex flex-col justify-between ${
                  isSelected
                    ? 'bg-white/[0.12] border-white/30 text-white shadow-sm'
                    : 'bg-[#121317] border-white/5 text-zinc-400 hover:border-white/15 hover:text-zinc-200 hover:bg-white/[0.03]'
                }`}
              >
                <div className="flex items-center justify-between w-full">
                  <span
                    className={`text-[11px] font-semibold tracking-tight ${
                      isSelected ? 'text-white' : 'text-zinc-200'
                    }`}
                  >
                    {p.name}
                  </span>
                  <div className="flex items-center space-x-1">
                    <span
                      className={`text-[9px] px-1.5 py-0.2 rounded font-sans ${
                        isSelected ? 'bg-white/20 text-white' : 'bg-white/5 text-zinc-400'
                      }`}
                    >
                      {p.tag}
                    </span>
                    {isSelected && <Check className="w-2.5 h-2.5 text-white stroke-[2.5]" />}
                  </div>
                </div>
                <div className="mt-1 text-[10px] font-mono text-zinc-400">
                  {p.primary || 'Manual IP'}
                </div>
              </button>
            );
          })}
        </div>

        {/* Custom / Editable DNS Input Fields */}
        <div className="p-3 rounded-xl bg-[#121317] border border-white/5 space-y-2.5">
          <div className="flex items-center justify-between">
            <span className="text-[10px] font-semibold text-zinc-300 uppercase tracking-wider">
              Custom Resolver Settings
            </span>
            <span className="text-[9px] text-zinc-500 font-mono">IPv4 Addresses</span>
          </div>

          <div className="grid grid-cols-2 md:grid-cols-[1fr_1fr_auto] gap-2 md:items-end">
            <div className="space-y-1">
              <div className="flex items-center justify-between text-[10px] text-zinc-400 h-4">
                <span>Primary DNS</span>
              </div>
              <input
                type="text"
                value={primaryDns}
                onChange={(e) => {
                  setPrimaryDns(e.target.value);
                  setDnsProvider('custom');
                }}
                placeholder="1.1.1.1"
                className="w-full bg-black/50 border border-white/10 focus:border-white/30 focus:ring-1 focus:ring-white/10 rounded-xl px-2.5 py-1.5 text-xs text-zinc-200 font-mono outline-none"
              />
            </div>
            <div className="space-y-1">
              <div className="flex items-center justify-between text-[10px] text-zinc-400 h-4">
                <span>Secondary DNS</span>
                <span className="text-[9px] text-zinc-500 font-sans">Optional</span>
              </div>
              <input
                type="text"
                value={secondaryDns}
                onChange={(e) => {
                  setSecondaryDns(e.target.value);
                  setDnsProvider('custom');
                }}
                placeholder="1.0.0.1"
                className="w-full bg-black/50 border border-white/10 focus:border-white/30 focus:ring-1 focus:ring-white/10 rounded-xl px-2.5 py-1.5 text-xs text-zinc-200 font-mono outline-none"
              />
            </div>

            <div className="col-span-2 md:col-span-1 pt-1 md:pt-0 flex justify-end">
              <button
                type="button"
                onClick={() => void handleSaveCustomDns()}
                className="px-3.5 py-1.5 rounded-xl bg-white hover:bg-zinc-200 text-black text-xs font-semibold will-change-transform transition-transform duration-150 active:scale-95 shadow-md flex items-center space-x-1.5 cursor-pointer whitespace-nowrap"
              >
                <Check className="w-3 h-3 text-black stroke-[2.5]" />
                <span>Save & Apply DNS</span>
              </button>
            </div>
          </div>
        </div>
      </div>
    );
  }
);

DnsSettingsCard.displayName = 'DnsSettingsCard';

