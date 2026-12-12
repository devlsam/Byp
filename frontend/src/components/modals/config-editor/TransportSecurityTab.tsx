import React from 'react';
import type { ProfileFormState, SupportedNetwork, SupportedSecurity } from '../../../utils/profileParser';
import { CheckboxField, NumberField, SelectField, TextField } from './EditorFields';

interface TransportSecurityTabProps {
  form: ProfileFormState;
  setForm: React.Dispatch<React.SetStateAction<ProfileFormState>>;
}

const NETWORK_OPTIONS: { id: SupportedNetwork; label: string }[] = [
  { id: 'raw', label: 'RAW / TCP' },
  { id: 'xhttp', label: 'XHTTP' },
  { id: 'httpupgrade', label: 'HTTPUpgrade' },
  { id: 'ws', label: 'WebSocket' },
  { id: 'grpc', label: 'gRPC' },
  { id: 'kcp', label: 'mKCP' },
];

const FINGERPRINTS = [
  'chrome',
  'firefox',
  'safari',
  'ios',
  'android',
  'edge',
  '360',
  'qq',
  'random',
  'randomized',
];

const XHTTP_MODES = ['auto', 'packet-up', 'stream-up', 'stream-one'];

const HEADER_CAMOUFLAGE_OPTIONS = [
  { value: 'none', label: 'none' },
  { value: 'http', label: 'http (HTTP header spoof)' },
];

const XHTTP_EXTRA_TEMPLATE = JSON.stringify(
  {
    scMaxEachPostBytes: 1000000,
    scMinPostsIntervalMs: 30,
    xmux: {
      maxConcurrency: '16-32',
      maxConnections: 0,
      cMaxReuseTimes: '64-128',
      hMaxRequestTimes: '600-900',
      hKeepAlivePeriod: 0,
    },
  },
  null,
  2
);

export const TransportSecurityTab: React.FC<TransportSecurityTabProps> = ({ form, setForm }) => {
  const patchField = <K extends keyof ProfileFormState>(key: K, value: ProfileFormState[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const isFixedTransport =
    form.protocol === 'hysteria' ||
    form.protocol === 'masque' ||
    form.protocol === 'wireguard' ||
    form.protocol === 'freedom';

  return (
    <div className="space-y-4">
      {/* Transport Network */}
      {form.protocol === 'wireguard' || form.protocol === 'freedom' ? (
        <div className="p-3 rounded-xl bg-white/[0.03] border border-white/10 text-[11px] text-zinc-400">
          {form.protocol === 'wireguard'
            ? 'WireGuard uses its own UDP transport. Configure obfuscation noise or Dialer Proxy chaining in the Anti-Censor tab.'
            : 'Freedom outbound dials directly without an overlay transport. Configure Fragment or DomainStrategy in the Anti-Censor tab.'}
        </div>
      ) : (
        <>
          <div>
            <label className="text-[11px] font-medium text-zinc-400 block mb-1.5">Transport Layer</label>
            {isFixedTransport ? (
              <div className="px-3 py-2 rounded-xl modern-surface text-xs text-zinc-300 font-mono uppercase">
                {form.protocol} (native transport)
              </div>
            ) : (
              <div className="grid grid-cols-3 gap-1.5">
                {NETWORK_OPTIONS.map((net) => {
                  const active = form.network === net.id || (net.id === 'raw' && form.network === 'tcp');
                  return (
                    <button
                      key={net.id}
                      type="button"
                      onClick={() => patchField('network', net.id)}
                      className={`py-1.5 px-2 rounded-xl text-[10px] font-semibold border transition-colors ${
                        active
                          ? 'bg-white text-black border-white'
                          : 'bg-[#111216] text-zinc-400 border-white/10 hover:text-white hover:border-white/25'
                      }`}
                    >
                      {net.label}
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          {/* RAW / TCP Header */}
          {(form.network === 'raw' || form.network === 'tcp') && !isFixedTransport && (
            <div className="space-y-3 pt-1 border-t border-white/5">
              <SelectField
                label="Header Camouflage"
                value={form.headerType}
                onChange={(v) => patchField('headerType', v)}
                options={HEADER_CAMOUFLAGE_OPTIONS}
              />
              {form.headerType === 'http' && (
                <div className="grid grid-cols-2 gap-3">
                  <TextField
                    label="HTTP Path"
                    value={form.path}
                    onChange={(v) => patchField('path', v)}
                    placeholder="/"
                  />
                  <TextField
                    label="HTTP Host"
                    value={form.hostHeader}
                    onChange={(v) => patchField('hostHeader', v)}
                    placeholder="cdn.example.com"
                  />
                </div>
              )}
            </div>
          )}

          {/* XHTTP / SplitHTTP */}
          {form.network === 'xhttp' && (
            <div className="space-y-3 pt-1 border-t border-white/5">
              <div className="grid grid-cols-2 gap-2.5">
                <SelectField
                  label="XHTTP Mode"
                  value={form.xhttpMode}
                  onChange={(v) => patchField('xhttpMode', v)}
                  options={XHTTP_MODES}
                  selectClassName="w-full modern-surface rounded-xl px-2.5 py-2 text-xs text-white bg-[#181a20] focus:outline-none focus:border-white/30"
                />
                <TextField
                  label="Host"
                  value={form.hostHeader}
                  onChange={(v) => patchField('hostHeader', v)}
                  placeholder="Optional"
                />
              </div>
              <TextField
                label="Path"
                value={form.path}
                onChange={(v) => patchField('path', v)}
                placeholder="/xhttp"
              />
              <div>
                <div className="flex items-center justify-between mb-1">
                  <label className="text-[11px] font-medium text-zinc-400">
                    XHTTP Extra JSON <span className="text-zinc-500">(xmux, downloadSettings, padding)</span>
                  </label>
                  <button
                    type="button"
                    onClick={() => patchField('xhttpExtraJson', XHTTP_EXTRA_TEMPLATE)}
                    className="text-[10px] text-zinc-400 hover:text-white underline"
                  >
                    Insert XMUX Preset
                  </button>
                </div>
                <textarea
                  value={form.xhttpExtraJson}
                  onChange={(e) => patchField('xhttpExtraJson', e.target.value)}
                  rows={3}
                  spellCheck={false}
                  className="w-full modern-surface rounded-xl p-2.5 text-[10px] text-zinc-300 font-mono focus:outline-none focus:border-white/30 resize-none"
                  placeholder='{"xmux": {"maxConcurrency": "16-32"}}'
                />
              </div>
            </div>
          )}

          {/* WebSocket / HTTPUpgrade */}
          {(form.network === 'ws' || form.network === 'httpupgrade') && (
            <div className="grid grid-cols-3 gap-2 pt-1 border-t border-white/5">
              <TextField
                className={form.network === 'ws' ? '' : 'col-span-1'}
                label="Path"
                value={form.path}
                onChange={(v) => patchField('path', v)}
                placeholder="/"
              />
              <TextField
                className={form.network === 'ws' ? '' : 'col-span-2'}
                label="Host Header"
                value={form.hostHeader}
                onChange={(v) => patchField('hostHeader', v)}
                placeholder="Optional"
              />
              {form.network === 'ws' && (
                <NumberField
                  label="Heartbeat (s)"
                  value={form.wsHeartbeat}
                  onChange={(v) => patchField('wsHeartbeat', v)}
                  placeholder="0"
                />
              )}
            </div>
          )}

          {/* gRPC */}
          {form.network === 'grpc' && (
            <div className="space-y-2 pt-1 border-t border-white/5">
              <div className="grid grid-cols-2 gap-3">
                <TextField
                  label="Service Name"
                  value={form.serviceName || form.path}
                  onChange={(v) => setForm((f) => ({ ...f, serviceName: v, path: v }))}
                  placeholder="grpc-service"
                />
                <TextField
                  label="Authority"
                  value={form.grpcAuthority}
                  onChange={(v) => patchField('grpcAuthority', v)}
                  placeholder="Optional"
                />
              </div>
              <CheckboxField
                label="Enable gRPC Multi-Mode"
                checked={form.grpcMultiMode}
                onChange={(v) => patchField('grpcMultiMode', v)}
              />
            </div>
          )}

          {/* mKCP */}
          {form.network === 'kcp' && (
            <div className="grid grid-cols-2 gap-3 pt-1 border-t border-white/5">
              <NumberField
                label="MTU"
                value={form.kcpMtu}
                onChange={(v) => patchField('kcpMtu', v)}
              />
              <NumberField
                label="TTI (ms)"
                value={form.kcpTti}
                onChange={(v) => patchField('kcpTti', v)}
              />
            </div>
          )}

          {/* Security Layer */}
          <div className="pt-2 border-t border-white/10 space-y-3">
            <div>
              <label className="text-[11px] font-medium text-zinc-400 block mb-1.5">Security</label>
              <div className="grid grid-cols-3 gap-1.5">
                {(['none', 'tls', 'reality'] as SupportedSecurity[]).map((sec) => (
                  <button
                    key={sec}
                    type="button"
                    onClick={() => patchField('security', sec)}
                    className={`py-1.5 rounded-xl text-[10px] font-semibold uppercase border transition-colors ${
                      form.security === sec
                        ? 'bg-white text-black border-white'
                        : 'bg-[#111216] text-zinc-400 border-white/10 hover:text-white'
                    }`}
                  >
                    {sec}
                  </button>
                ))}
              </div>
            </div>

            {form.security === 'tls' && (
              <div className="space-y-3">
                <div className="grid grid-cols-2 gap-3">
                  <TextField
                    label="SNI (Server Name)"
                    value={form.serverName}
                    onChange={(v) => patchField('serverName', v)}
                    placeholder={form.server || 'example.com'}
                  />
                  <SelectField
                    label="uTLS Fingerprint"
                    value={form.fingerprint}
                    onChange={(v) => patchField('fingerprint', v)}
                    options={[{ value: '', label: 'default' }, ...FINGERPRINTS]}
                  />
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <TextField
                    label="ALPN (CSV)"
                    value={form.alpn}
                    onChange={(v) => patchField('alpn', v)}
                    placeholder="h2,http/1.1"
                  />
                  <TextField
                    label="Verify Peer By Name (vcn)"
                    value={form.verifyPeerCertByName}
                    onChange={(v) => patchField('verifyPeerCertByName', v)}
                    placeholder="Optional cert CN/SAN"
                  />
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <TextField
                    label="Pinned Cert SHA256 (pcs)"
                    value={form.pinnedPeerCertSha256}
                    onChange={(v) => patchField('pinnedPeerCertSha256', v)}
                    placeholder="Hex SHA-256"
                  />
                  <TextField
                    label="ECH Config List"
                    value={form.echConfigList}
                    onChange={(v) => patchField('echConfigList', v)}
                    placeholder="Base64 ECH or DoH URL"
                  />
                </div>
              </div>
            )}

            {form.security === 'reality' && (
              <div className="space-y-3">
                <div className="grid grid-cols-2 gap-3">
                  <TextField
                    label="SNI (Dest Site)"
                    value={form.serverName}
                    onChange={(v) => patchField('serverName', v)}
                    placeholder="www.google.com"
                  />
                  <SelectField
                    label="uTLS Fingerprint"
                    value={form.fingerprint || 'chrome'}
                    onChange={(v) => patchField('fingerprint', v)}
                    options={FINGERPRINTS}
                  />
                </div>
                <TextField
                  label="Public Key (pbk)"
                  value={form.publicKey}
                  onChange={(v) => patchField('publicKey', v)}
                  placeholder="REALITY x25519 public key"
                />
                <div className="grid grid-cols-2 gap-3">
                  <TextField
                    label="Short ID (sid)"
                    value={form.shortId}
                    onChange={(v) => patchField('shortId', v)}
                    placeholder="a1b2c3d4"
                  />
                  <TextField
                    label="SpiderX (spx)"
                    value={form.spiderX}
                    onChange={(v) => patchField('spiderX', v)}
                    placeholder="/"
                  />
                </div>
                <TextField
                  label="ML-DSA-65 Verify (pqv)"
                  value={form.mldsa65Verify}
                  onChange={(v) => patchField('mldsa65Verify', v)}
                  placeholder="Optional ML-DSA-65 verify key"
                />
              </div>
            )}
          </div>
        </>
      )}
    </div>
  );
};
