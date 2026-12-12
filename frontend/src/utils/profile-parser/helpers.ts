import type { Profile } from '../../../bindings/changeme/internal/storage/models';
import type {
  ProfileBadgeInfo,
  ProfileFormState,
  SupportedNetwork,
  SupportedProtocol,
} from './types';

const UTILITY_PROTOCOLS = new Set(['blackhole', 'dns', 'loopback']);

export function isUtilityOutbound(ob: any): boolean {
  if (!ob || typeof ob !== 'object') return false;
  const p = String(ob.protocol || '').toLowerCase();
  const t = String(ob.tag || '').toLowerCase();
  if (UTILITY_PROTOCOLS.has(p)) return true;
  if (p === 'freedom' && ['direct', 'fragment', 'noise', 'frag', 'bypass', 'freedom'].includes(t)) {
    return true;
  }
  return ['direct', 'block', 'api'].includes(t);
}

export function deepClone<T>(obj: T): T {
  return obj === null || obj === undefined ? obj : JSON.parse(JSON.stringify(obj));
}

/**
 * Safely decodes percent-encoded UTF-8 sequences (e.g. %F0%9F%87%A9 -> emoji) up to 2 passes
 * without throwing on malformed '%' sequences.
 */
export function formatDisplayName(name?: string | null): string {
  let cur = (name || '').trim();
  for (let i = 0; i < 2 && cur.includes('%'); i++) {
    try {
      const next = decodeURIComponent(cur);
      if (!next || next === cur) break;
      cur = next;
    } catch {
      break;
    }
  }
  return cur;
}

export function normalizeProtocol(proto?: string): SupportedProtocol {
  const p = String(proto || 'vless').toLowerCase().trim();
  switch (p) {
    case 'vless':
    case 'vmess':
    case 'trojan':
    case 'shadowsocks':
    case 'hysteria':
    case 'wireguard':
    case 'socks':
    case 'http':
    case 'masque':
    case 'freedom':
      return p;
    case 'ss':
      return 'shadowsocks';
    case 'hysteria2':
    case 'hy2':
      return 'hysteria';
    case 'wg':
      return 'wireguard';
    default:
      return 'vless';
  }
}

export function normalizeNetwork(net?: string, proto?: string): SupportedNetwork {
  if (proto === 'hysteria') return 'hysteria';
  if (proto === 'masque') return 'masque';
  const n = String(net || '').toLowerCase().trim();
  switch (n) {
    case 'raw':
    case 'tcp':
    case 'xhttp':
    case 'httpupgrade':
    case 'ws':
    case 'grpc':
    case 'kcp':
    case 'hysteria':
    case 'masque':
      return n;
    case 'splithttp':
      return 'xhttp';
    case 'websocket':
      return 'ws';
    case 'mkcp':
      return 'kcp';
    case 'gun':
      return 'grpc';
    default:
      return 'raw';
  }
}

/**
 * Extracts concise UI badges for ProfileRow and ConfigsTab protocol filtering.
 */
export function extractProfileBadges(profile: Profile): ProfileBadgeInfo {
  const info: ProfileBadgeInfo = {
    protocol: (profile.protocol || 'unknown').toLowerCase(),
    hasFragment: false,
    hasNoise: false,
    isChained: Boolean(profile.chainProfileId),
  };

  if (!profile.outboundJson) return info;

  try {
    const parsed = JSON.parse(profile.outboundJson);
    let primary = parsed;
    if (Array.isArray(parsed?.outbounds)) {
      primary = parsed.outbounds.find((o: any) => !isUtilityOutbound(o)) || parsed.outbounds[0] || {};
      if (parsed.outbounds.some((o: any) => o?.protocol === 'freedom' && o?.settings?.fragment)) {
        info.hasFragment = true;
      }
      if (
        parsed.outbounds.some(
          (o: any) => o?.protocol === 'freedom' && (o?.settings?.noises || o?.settings?.noise)
        )
      ) {
        info.hasNoise = true;
      }
    }

    const ss = primary?.streamSettings;
    if (ss) {
      if (ss.network && ss.network !== info.protocol) {
        info.network = ss.network === 'splithttp' ? 'xhttp' : ss.network;
      }
      if (ss.security && ss.security !== 'none') {
        info.security = ss.security;
      }
      if (ss.sockopt?.dialerProxy) {
        info.isChained = true;
      }
      if (ss.finalmask) {
        if (Array.isArray(ss.finalmask.tcp) && ss.finalmask.tcp.some((m: any) => m?.type === 'fragment')) {
          info.hasFragment = true;
        }
        if (Array.isArray(ss.finalmask.udp) && ss.finalmask.udp.some((m: any) => m?.type === 'noise')) {
          info.hasNoise = true;
        }
      }
    }
  } catch {
    // Ignore parse error for badge preview
  }

  return info;
}

export function createEmptyProfileForm(protocol: SupportedProtocol = 'vless'): ProfileFormState {
  return {
    protocol,
    name: `custom-${protocol}`,
    server: '',
    port: protocol === 'wireguard' ? 51820 : protocol === 'socks' ? 1080 : 443,
    uuid: '',
    password: '',
    username: '',
    method: protocol === 'shadowsocks' ? 'aes-256-gcm' : 'auto',
    encryption: 'none',
    flow: '',
    uot: false,
    wgSecretKey: '',
    wgPublicKey: '',
    wgPreSharedKey: '',
    wgAddress: '172.16.0.2/32',
    wgMtu: 1280,
    wgReserved: '',
    wgKeepAlive: 25,
    hy2ObfsPassword: '',
    hy2Ports: '',
    hy2HopInterval: 30,
    hy2UpMbps: '',
    hy2DownMbps: '',
    masqueRemoteDns: '1.1.1.1,8.8.8.8',
    network: protocol === 'hysteria' ? 'hysteria' : protocol === 'masque' ? 'masque' : 'raw',
    headerType: 'none',
    path: '/',
    hostHeader: '',
    serviceName: '',
    grpcAuthority: '',
    grpcMultiMode: false,
    xhttpMode: 'auto',
    xhttpExtraJson: '',
    kcpMtu: 1350,
    kcpTti: 50,
    wsHeartbeat: 0,
    security: protocol === 'trojan' || protocol === 'hysteria' || protocol === 'masque' ? 'tls' : 'none',
    serverName: '',
    alpn: '',
    fingerprint: 'chrome',
    echConfigList: '',
    pinnedPeerCertSha256: '',
    verifyPeerCertByName: '',
    publicKey: '',
    shortId: '',
    spiderX: '',
    mldsa65Verify: '',
    chainProfileId: '',
    dialerProxy: '',
    fragmentMode: 'none',
    fragmentPackets: 'tlshello',
    fragmentLength: '100-200',
    fragmentDelay: '10-20',
    noiseEnabled: false,
    noiseType: 'rand',
    noisePacket: '10-20',
    noiseDelay: '10-16',
    finalMaskJson: '',
    muxEnabled: false,
    muxConcurrency: 8,
    muxXudpConcurrency: 16,
    tcpFastOpen: false,
    tcpKeepAliveInterval: 0,
    tcpCongestion: '',
    domainStrategy: '',
    rawBaseOutbound: null,
    rawRootContainer: null,
  };
}

