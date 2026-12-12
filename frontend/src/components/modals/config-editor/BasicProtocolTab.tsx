import React from 'react';
import {
  normalizeNetwork,
  type ProfileFormState,
  type SupportedProtocol,
} from '../../../utils/profileParser';
import { CheckboxField, NumberField, SelectField, TextField } from './EditorFields';

interface BasicProtocolTabProps {
  form: ProfileFormState;
  setForm: React.Dispatch<React.SetStateAction<ProfileFormState>>;
}

const PROTOCOL_OPTIONS: { id: SupportedProtocol; label: string }[] = [
  { id: 'vless', label: 'VLESS' },
  { id: 'vmess', label: 'VMess' },
  { id: 'trojan', label: 'Trojan' },
  { id: 'shadowsocks', label: 'SS / 2022' },
  { id: 'hysteria', label: 'Hysteria2' },
  { id: 'wireguard', label: 'WireGuard' },
  { id: 'socks', label: 'SOCKS5' },
  { id: 'http', label: 'HTTP(S)' },
  { id: 'masque', label: 'MASQUE' },
  { id: 'freedom', label: 'Freedom' },
];

const SS_CIPHERS = [
  'aes-256-gcm',
  'aes-128-gcm',
  'chacha20-ietf-poly1305',
  '2022-blake3-aes-128-gcm',
  '2022-blake3-aes-256-gcm',
  '2022-blake3-chacha20-poly1305',
  'xchacha20-ietf-poly1305',
  'none',
];

const VMESS_SECURITIES = ['auto', 'aes-128-gcm', 'chacha20-poly1305', 'none', 'zero'];

const VLESS_FLOWS = [
  { value: '', label: 'none' },
  { value: 'xtls-rprx-vision', label: 'xtls-rprx-vision' },
  { value: 'xtls-rprx-vision-udp443', label: 'xtls-rprx-vision-udp443' },
];

export const BasicProtocolTab: React.FC<BasicProtocolTabProps> = ({ form, setForm }) => {
  const patchField = <K extends keyof ProfileFormState>(key: K, value: ProfileFormState[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const handleProtocolChange = (nextProto: SupportedProtocol) => {
    setForm((prev) => ({
      ...prev,
      protocol: nextProto,
      network: normalizeNetwork(prev.network, nextProto),
      security:
        nextProto === 'trojan' || nextProto === 'hysteria' || nextProto === 'masque'
          ? prev.security === 'none'
            ? 'tls'
            : prev.security
          : prev.security,
      port:
        nextProto === 'wireguard' && prev.port === 443
          ? 51820
          : nextProto === 'socks' && prev.port === 443
            ? 1080
            : prev.port,
      method:
        nextProto === 'shadowsocks' && (!prev.method || prev.method === 'auto')
          ? 'aes-256-gcm'
          : nextProto === 'vmess' && !VMESS_SECURITIES.includes(prev.method)
            ? 'auto'
            : prev.method,
    }));
  };

  return (
    <div className="space-y-4">
      {/* Protocol Selector */}
      <div>
        <label className="text-[11px] font-medium text-zinc-400 block mb-1.5">Protocol</label>
        <div className="flex flex-wrap gap-1.5">
          {PROTOCOL_OPTIONS.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => handleProtocolChange(p.id)}
              className={`py-1.5 px-2.5 rounded-xl text-[10px] font-semibold uppercase tracking-wide whitespace-nowrap border transition-colors ${
                form.protocol === p.id
                  ? 'bg-white text-black border-white shadow-sm'
                  : 'bg-[#111216] text-zinc-400 border-white/10 hover:text-white hover:border-white/25'
              }`}
            >
              {p.label}
            </button>
          ))}
        </div>
      </div>

      {/* Remark / Name */}
      <TextField
        label="Remark / Name"
        value={form.name}
        onChange={(v) => patchField('name', v)}
        placeholder="Node Name"
        mono={false}
      />

      {/* Endpoint (Hidden only for pure Freedom) */}
      {form.protocol !== 'freedom' && (
        <div className="grid grid-cols-3 gap-3">
          <TextField
            className="col-span-2"
            label={form.protocol === 'wireguard' ? 'Peer Endpoint Host / IP' : 'Server Address'}
            value={form.server}
            onChange={(v) => patchField('server', v)}
            placeholder={form.protocol === 'wireguard' ? '162.159.192.1' : 'example.com'}
          />
          <NumberField
            label="Port"
            value={form.port}
            onChange={(v) => patchField('port', v)}
            placeholder="443"
          />
        </div>
      )}

      {/* VLESS Auth */}
      {form.protocol === 'vless' && (
        <div className="space-y-3 pt-1 border-t border-white/5">
          <div className="grid grid-cols-2 gap-3">
            <TextField
              label="UUID"
              value={form.uuid}
              onChange={(v) => patchField('uuid', v)}
              placeholder="uuid..."
            />
            <SelectField
              label="Flow"
              value={form.flow}
              onChange={(v) => patchField('flow', v)}
              options={VLESS_FLOWS}
            />
          </div>
          <TextField
            label={
              <>
                VLESS Encryption <span className="text-zinc-500">(Xray v25/v26 PQ / X25519)</span>
              </>
            }
            value={form.encryption}
            onChange={(v) => patchField('encryption', v)}
            placeholder="none"
          />
        </div>
      )}

      {/* VMess Auth */}
      {form.protocol === 'vmess' && (
        <div className="grid grid-cols-2 gap-3 pt-1 border-t border-white/5">
          <TextField
            label="UUID"
            value={form.uuid}
            onChange={(v) => patchField('uuid', v)}
            placeholder="uuid..."
          />
          <SelectField
            label="Security"
            value={form.method}
            onChange={(v) => patchField('method', v)}
            options={VMESS_SECURITIES}
          />
        </div>
      )}

      {/* Trojan Auth */}
      {form.protocol === 'trojan' && (
        <div className="pt-1 border-t border-white/5">
          <TextField
            label="Password"
            value={form.password}
            onChange={(v) => patchField('password', v)}
            placeholder="Trojan password"
          />
        </div>
      )}

      {/* Shadowsocks / SS-2022 */}
      {form.protocol === 'shadowsocks' && (
        <div className="space-y-3 pt-1 border-t border-white/5">
          <div className="grid grid-cols-2 gap-3">
            <SelectField
              label="Cipher / Method"
              value={form.method}
              onChange={(v) => patchField('method', v)}
              options={SS_CIPHERS}
              mono
            />
            <TextField
              label="Password / PSK"
              value={form.password}
              onChange={(v) => patchField('password', v)}
              placeholder="Password"
            />
          </div>
          <CheckboxField
            label="Enable UDP over TCP (UoT)"
            checked={form.uot}
            onChange={(v) => patchField('uot', v)}
          />
        </div>
      )}

      {/* Hysteria2 Auth + Salamander + UDPHop + Brutal */}
      {form.protocol === 'hysteria' && (
        <div className="space-y-3 pt-2 border-t border-white/5">
          <div className="grid grid-cols-2 gap-3">
            <TextField
              label="Auth Password"
              value={form.password}
              onChange={(v) => patchField('password', v)}
              placeholder="user:pass or auth secret"
            />
            <TextField
              label="Salamander Obfs"
              value={form.hy2ObfsPassword}
              onChange={(v) => patchField('hy2ObfsPassword', v)}
              placeholder="Optional obfs password"
            />
          </div>
          <div className="grid grid-cols-2 gap-2.5">
            <TextField
              label="Port Hopping Range"
              value={form.hy2Ports}
              onChange={(v) => patchField('hy2Ports', v)}
              placeholder="20000-30000"
            />
            <NumberField
              label="Hop Interval (s)"
              value={form.hy2HopInterval}
              onChange={(v) => patchField('hy2HopInterval', v)}
              placeholder="30"
            />
          </div>
          <div className="grid grid-cols-2 gap-2.5">
            <TextField
              label="Up (Brutal)"
              value={form.hy2UpMbps}
              onChange={(v) => patchField('hy2UpMbps', v)}
              placeholder="50 mbps"
            />
            <TextField
              label="Down (Brutal)"
              value={form.hy2DownMbps}
              onChange={(v) => patchField('hy2DownMbps', v)}
              placeholder="100 mbps"
            />
          </div>
        </div>
      )}

      {/* WireGuard */}
      {form.protocol === 'wireguard' && (
        <div className="space-y-3 pt-2 border-t border-white/5">
          <TextField
            label="Private Key (SecretKey)"
            value={form.wgSecretKey}
            onChange={(v) => patchField('wgSecretKey', v)}
            placeholder="Base64 private key"
          />
          <TextField
            label="Peer Public Key"
            value={form.wgPublicKey}
            onChange={(v) => patchField('wgPublicKey', v)}
            placeholder="Base64 server public key"
          />
          <div className="grid grid-cols-2 gap-3">
            <TextField
              label="Local Address(es)"
              value={form.wgAddress}
              onChange={(v) => patchField('wgAddress', v)}
              placeholder="172.16.0.2/32"
            />
            <TextField
              label="Pre-Shared Key (Optional)"
              value={form.wgPreSharedKey}
              onChange={(v) => patchField('wgPreSharedKey', v)}
              placeholder="Optional"
            />
          </div>
          <div className="grid grid-cols-3 gap-3">
            <NumberField
              label="MTU"
              value={form.wgMtu}
              onChange={(v) => patchField('wgMtu', v)}
            />
            <NumberField
              label="KeepAlive (s)"
              value={form.wgKeepAlive}
              onChange={(v) => patchField('wgKeepAlive', v)}
            />
            <TextField
              label="Reserved (WARP)"
              value={form.wgReserved}
              onChange={(v) => patchField('wgReserved', v)}
              placeholder="0,0,0"
            />
          </div>
        </div>
      )}

      {/* SOCKS5 / HTTP */}
      {(form.protocol === 'socks' || form.protocol === 'http') && (
        <div className="grid grid-cols-2 gap-3 pt-2 border-t border-white/5">
          <TextField
            label="Username (Optional)"
            value={form.username}
            onChange={(v) => patchField('username', v)}
          />
          <TextField
            label="Password (Optional)"
            value={form.password}
            onChange={(v) => patchField('password', v)}
          />
        </div>
      )}

      {/* MASQUE */}
      {form.protocol === 'masque' && (
        <div className="space-y-2 pt-2 border-t border-white/5">
          <TextField
            label="Remote DNS (CSV)"
            value={form.masqueRemoteDns}
            onChange={(v) => patchField('masqueRemoteDns', v)}
            placeholder="1.1.1.1,8.8.8.8"
          />
          <p className="text-[10px] text-zinc-500">
            For Cloudflare MASQUE WARP credentials (`streamSettings.masqueSettings.warp`), paste or edit keys in the JSON tab — Form edits preserve them losslessly.
          </p>
        </div>
      )}
    </div>
  );
};
