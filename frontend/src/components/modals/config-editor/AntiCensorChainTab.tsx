import React, { useState, useRef, useEffect } from 'react';
import type { Profile } from '../../../../bindings/changeme/internal/storage/models';
import { ChevronDown, Check } from '../../../icons';
import { formatDisplayName, type FragmentPresetMode, type ProfileFormState } from '../../../utils/profileParser';

interface AntiCensorChainTabProps {
  form: ProfileFormState;
  setForm: React.Dispatch<React.SetStateAction<ProfileFormState>>;
  allProfiles: Profile[];
  currentProfileId?: string;
}

export const AntiCensorChainTab: React.FC<AntiCensorChainTabProps> = ({
  form,
  setForm,
  allProfiles,
  currentProfileId,
}) => {
  const [showRawFinalMask, setShowRawFinalMask] = useState(Boolean(form.finalMaskJson.trim()));
  const [chainOpen, setChainOpen] = useState(false);
  const chainRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (form.finalMaskJson.trim()) {
      setShowRawFinalMask(true);
    }
  }, [form.finalMaskJson]);

  const chainCandidates = allProfiles.filter((p) => p.id !== currentProfileId);
  const selectedChain = chainCandidates.find((p) => p.id === form.chainProfileId);

  useEffect(() => {
    if (!chainOpen) return;
    const handleOutside = (e: MouseEvent) => {
      if (chainRef.current && !chainRef.current.contains(e.target as Node)) {
        setChainOpen(false);
      }
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setChainOpen(false);
    };
    window.addEventListener('mousedown', handleOutside);
    window.addEventListener('keydown', handleKey);
    return () => {
      window.removeEventListener('mousedown', handleOutside);
      window.removeEventListener('keydown', handleKey);
    };
  }, [chainOpen]);

  return (
    <div className="space-y-4">
      {/* Proxy Chaining (Bounded Custom Dropdown so long names never overflow window) */}
      <div ref={chainRef} className="p-3 rounded-2xl bg-white/[0.03] border border-white/10 space-y-2 relative">
        <div className="flex items-center justify-between gap-2">
          <label className="text-[11px] font-semibold text-white truncate">Proxy Chaining (Dialer Proxy)</label>
          <span className="text-[9px] font-mono uppercase px-1.5 py-0.5 rounded bg-white/10 text-zinc-300 shrink-0">
            Multi-Hop
          </span>
        </div>

        <button
          type="button"
          onClick={() => setChainOpen((v) => !v)}
          className="w-full modern-surface rounded-xl px-3 py-2 text-xs text-white flex items-center justify-between gap-2 focus:outline-none focus:border-white/30 hover:border-white/25 transition-colors text-left"
        >
          <span className="truncate min-w-0 flex-1" dir="auto">
            {selectedChain
              ? `${formatDisplayName(selectedChain.name)} (${selectedChain.protocol.toUpperCase()} · ${selectedChain.server}:${selectedChain.port})`
              : 'Direct (No upstream chain hop)'}
          </span>
          <ChevronDown
            className={`w-3.5 h-3.5 text-zinc-400 shrink-0 transition-transform duration-150 ${
              chainOpen ? 'rotate-180' : ''
            }`}
          />
        </button>

        {chainOpen && (
          <div className="absolute left-3 right-3 top-[74px] z-30 bg-[#141519] border border-white/15 rounded-xl shadow-2xl max-h-48 overflow-y-auto p-1 space-y-0.5">
            <button
              type="button"
              onClick={() => {
                setForm((f) => ({ ...f, chainProfileId: '' }));
                setChainOpen(false);
              }}
              className={`w-full text-left px-2.5 py-1.5 rounded-lg text-xs flex items-center justify-between gap-2 min-w-0 ${
                !form.chainProfileId
                  ? 'bg-white text-black font-semibold'
                  : 'text-zinc-300 hover:bg-white/[0.08] hover:text-white'
              }`}
            >
              <span className="truncate min-w-0">Direct (No upstream chain hop)</span>
              {!form.chainProfileId && <Check className="w-3 h-3 shrink-0" />}
            </button>

            {chainCandidates.map((p) => {
              const isSelected = p.id === form.chainProfileId;
              const cleanName = formatDisplayName(p.name) || p.server;
              return (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => {
                    setForm((f) => ({ ...f, chainProfileId: p.id }));
                    setChainOpen(false);
                  }}
                  title={`${cleanName} (${p.protocol.toUpperCase()} · ${p.server}:${p.port})`}
                  className={`w-full text-left px-2.5 py-1.5 rounded-lg text-xs flex items-center justify-between gap-2 min-w-0 ${
                    isSelected
                      ? 'bg-white text-black font-semibold'
                      : 'text-zinc-300 hover:bg-white/[0.08] hover:text-white'
                  }`}
                >
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[11px]" dir="auto">
                      {cleanName}
                    </div>
                    <div
                      className={`truncate text-[9px] font-mono ${
                        isSelected ? 'text-black/70' : 'text-zinc-500'
                      }`}
                    >
                      {p.server}:{p.port}
                    </div>
                  </div>
                  <span
                    className={`text-[9px] font-mono uppercase px-1.5 py-0.5 rounded shrink-0 ${
                      isSelected ? 'bg-black/15 text-black' : 'bg-white/10 text-zinc-300'
                    }`}
                  >
                    {p.protocol}
                  </span>
                </button>
              );
            })}
          </div>
        )}

        {selectedChain && (
          <div className="text-[10px] font-mono text-zinc-400 bg-black/30 rounded-lg px-2.5 py-1.5 border border-white/5 truncate">
            Route: {formatDisplayName(form.name) || 'This Node'} → {formatDisplayName(selectedChain.name)} ({selectedChain.protocol.toUpperCase()}) → Internet
          </div>
        )}
      </div>

      {/* TLS Fragment Preset */}
      <div className="p-3 rounded-2xl bg-white/[0.03] border border-white/10 space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <label className="text-[11px] font-semibold text-white whitespace-nowrap">TLS Fragmentation</label>
          <div className="flex bg-black/40 p-0.5 rounded-lg border border-white/10 shrink-0">
            {(
              [
                { id: 'none', label: 'Off' },
                { id: 'finalmask', label: 'Mask' },
                { id: 'legacy_dialer', label: 'Dialer' },
              ] as { id: FragmentPresetMode; label: string }[]
            ).map((opt) => (
              <button
                key={opt.id}
                type="button"
                onClick={() => setForm((f) => ({ ...f, fragmentMode: opt.id }))}
                className={`px-2 py-0.5 rounded text-[10px] font-medium whitespace-nowrap ${
                  form.fragmentMode === opt.id
                    ? 'bg-white text-black font-semibold'
                    : 'text-zinc-400 hover:text-white'
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>

        {form.fragmentMode !== 'none' && (
          <div className="grid grid-cols-3 gap-2 pt-1">
            <div>
              <label className="text-[10px] text-zinc-400 block mb-1">Packets</label>
              <input
                type="text"
                value={form.fragmentPackets}
                onChange={(e) => setForm((f) => ({ ...f, fragmentPackets: e.target.value }))}
                className="w-full modern-surface rounded-lg px-2.5 py-1.5 text-xs text-white font-mono focus:outline-none"
                placeholder="tlshello"
              />
            </div>
            <div>
              <label className="text-[10px] text-zinc-400 block mb-1">Length</label>
              <input
                type="text"
                value={form.fragmentLength}
                onChange={(e) => setForm((f) => ({ ...f, fragmentLength: e.target.value }))}
                className="w-full modern-surface rounded-lg px-2.5 py-1.5 text-xs text-white font-mono focus:outline-none"
                placeholder="100-200"
              />
            </div>
            <div>
              <label className="text-[10px] text-zinc-400 block mb-1">Delay (ms)</label>
              <input
                type="text"
                value={form.fragmentDelay}
                onChange={(e) => setForm((f) => ({ ...f, fragmentDelay: e.target.value }))}
                className="w-full modern-surface rounded-lg px-2.5 py-1.5 text-xs text-white font-mono focus:outline-none"
                placeholder="10-20"
              />
            </div>
          </div>
        )}
      </div>

      {/* UDP Noise Preset (WireGuard / QUIC / UDP) */}
      <div className="p-3 rounded-2xl bg-white/[0.03] border border-white/10 space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="text-[11px] font-semibold text-white">UDP Packet Noise</div>
            <div className="text-[10px] text-zinc-500">Injects decoy UDP packets before handshake (ideal for WireGuard)</div>
          </div>
          <button
            type="button"
            onClick={() => setForm((f) => ({ ...f, noiseEnabled: !f.noiseEnabled }))}
            className={`px-2.5 py-1 rounded-lg text-[10px] font-semibold border shrink-0 ${
              form.noiseEnabled
                ? 'bg-white text-black border-white'
                : 'bg-black/40 text-zinc-400 border-white/10 hover:text-white'
            }`}
          >
            {form.noiseEnabled ? 'Enabled' : 'Off'}
          </button>
        </div>

        {form.noiseEnabled && (
          <div className="grid grid-cols-3 gap-2 pt-1">
            <div>
              <label className="text-[10px] text-zinc-400 block mb-1">Type</label>
              <select
                value={form.noiseType}
                onChange={(e) => setForm((f) => ({ ...f, noiseType: e.target.value }))}
                className="w-full modern-surface rounded-lg px-2 py-1.5 text-xs text-white bg-[#181a20] focus:outline-none"
              >
                <option value="rand">rand (bytes range)</option>
                <option value="str">str (UTF-8)</option>
                <option value="base64">base64</option>
                <option value="hex">hex</option>
              </select>
            </div>
            <div>
              <label className="text-[10px] text-zinc-400 block mb-1">
                {form.noiseType === 'rand' ? 'Byte Len Range' : 'Payload'}
              </label>
              <input
                type="text"
                value={form.noisePacket}
                onChange={(e) => setForm((f) => ({ ...f, noisePacket: e.target.value }))}
                className="w-full modern-surface rounded-lg px-2.5 py-1.5 text-xs text-white font-mono focus:outline-none"
                placeholder={form.noiseType === 'rand' ? '10-20' : 'hello'}
              />
            </div>
            <div>
              <label className="text-[10px] text-zinc-400 block mb-1">Delay (ms)</label>
              <input
                type="text"
                value={form.noiseDelay}
                onChange={(e) => setForm((f) => ({ ...f, noiseDelay: e.target.value }))}
                className="w-full modern-surface rounded-lg px-2.5 py-1.5 text-xs text-white font-mono focus:outline-none"
                placeholder="10-16"
              />
            </div>
          </div>
        )}
      </div>

      {/* Mux & Sockopt */}
      <div className="p-3 rounded-2xl bg-white/[0.03] border border-white/10 space-y-2.5">
        <div className="flex items-center justify-between">
          <span className="text-[11px] font-semibold text-white">Mux & Socket Options</span>
          <label className="flex items-center space-x-1.5 text-[11px] text-zinc-300 cursor-pointer">
            <input
              type="checkbox"
              checked={form.muxEnabled}
              onChange={(e) => setForm((f) => ({ ...f, muxEnabled: e.target.checked }))}
              className="rounded border-white/20 bg-black/40 accent-white"
            />
            <span>Mux Enabled</span>
          </label>
        </div>

        {form.muxEnabled && (
          <div className="grid grid-cols-2 gap-2">
            <div>
              <label className="text-[10px] text-zinc-400 block mb-1">Mux Concurrency</label>
              <input
                type="number"
                value={form.muxConcurrency}
                onChange={(e) => setForm((f) => ({ ...f, muxConcurrency: Number(e.target.value) }))}
                className="w-full modern-surface rounded-lg px-2.5 py-1.5 text-xs text-white font-mono focus:outline-none"
              />
            </div>
            <div>
              <label className="text-[10px] text-zinc-400 block mb-1">XUDP Concurrency</label>
              <input
                type="number"
                value={form.muxXudpConcurrency}
                onChange={(e) => setForm((f) => ({ ...f, muxXudpConcurrency: Number(e.target.value) }))}
                className="w-full modern-surface rounded-lg px-2.5 py-1.5 text-xs text-white font-mono focus:outline-none"
              />
            </div>
          </div>
        )}

        <div className="grid grid-cols-3 gap-2">
          <div>
            <label className="text-[10px] text-zinc-400 block mb-1">Domain Strategy</label>
            <select
              value={form.domainStrategy}
              onChange={(e) => setForm((f) => ({ ...f, domainStrategy: e.target.value }))}
              className="w-full modern-surface rounded-lg px-2 py-1.5 text-xs text-white bg-[#181a20] focus:outline-none"
            >
              <option value="">Default</option>
              <option value="AsIs">AsIs</option>
              <option value="UseIP">UseIP</option>
              <option value="UseIPv4">UseIPv4</option>
              <option value="UseIPv6">UseIPv6</option>
            </select>
          </div>
          <div>
            <label className="text-[10px] text-zinc-400 block mb-1">KeepAlive (s)</label>
            <input
              type="number"
              value={form.tcpKeepAliveInterval}
              onChange={(e) => setForm((f) => ({ ...f, tcpKeepAliveInterval: Number(e.target.value) }))}
              className="w-full modern-surface rounded-lg px-2.5 py-1.5 text-xs text-white font-mono focus:outline-none"
              placeholder="0"
            />
          </div>
          <div className="flex items-end pb-1.5">
            <label className="flex items-center space-x-1.5 text-[11px] text-zinc-300 cursor-pointer">
              <input
                type="checkbox"
                checked={form.tcpFastOpen}
                onChange={(e) => setForm((f) => ({ ...f, tcpFastOpen: e.target.checked }))}
                className="rounded border-white/20 bg-black/40 accent-white"
              />
              <span>TCP Fast Open</span>
            </label>
          </div>
        </div>
      </div>

      {/* Collapsible Advanced FinalMask JSON */}
      <div className="pt-1">
        <button
          type="button"
          onClick={() => setShowRawFinalMask((v) => !v)}
          className="text-[11px] text-zinc-400 hover:text-white underline"
        >
          {showRawFinalMask ? 'Hide' : 'Show'} Raw FinalMask JSON (Sudoku / Header-Custom / XDNS / XICMP)
        </button>
        {showRawFinalMask && (
          <textarea
            value={form.finalMaskJson}
            onChange={(e) => setForm((f) => ({ ...f, finalMaskJson: e.target.value }))}
            rows={4}
            spellCheck={false}
            className="mt-2 w-full modern-surface rounded-xl p-2.5 text-[10px] text-zinc-300 font-mono focus:outline-none focus:border-white/30 resize-none"
            placeholder='{"tcp": [], "udp": []}'
          />
        )}
      </div>
    </div>
  );
};
