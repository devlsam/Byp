import type { Profile } from '../../../bindings/changeme/internal/storage/models';
import {
  createEmptyProfileForm,
  deepClone,
  formatDisplayName,
  isUtilityOutbound,
  normalizeNetwork,
  normalizeProtocol,
} from './helpers';
import type { ProfileFormState } from './types';

/**
 * Parses an existing Profile's OutboundJSON (supporting both flat Xray v26 and legacy nested schemas)
 * into a lossless ProfileFormState while preserving untouched fields in rawBaseOutbound/rawRootContainer.
 */
export function parseOutboundToForm(profile: Profile | null): ProfileFormState {
  if (!profile) {
    return createEmptyProfileForm('vless');
  }

  const base = createEmptyProfileForm(normalizeProtocol(profile.protocol));
  base.name = formatDisplayName(profile.name) || base.name;
  base.server = profile.server || '';
  base.port = profile.port || 443;
  base.chainProfileId = profile.chainProfileId || '';

  try {
    const parsed = JSON.parse(profile.outboundJson || '{}');
    let rootContainer: Record<string, any> | null = null;
    let primary: Record<string, any> = parsed;

    if (Array.isArray(parsed?.outbounds) && parsed.outbounds.length > 0) {
      rootContainer = parsed;
      primary = parsed.outbounds.find((o: any) => !isUtilityOutbound(o)) || parsed.outbounds[0];
    }

    base.rawRootContainer = rootContainer ? deepClone(rootContainer) : null;
    base.rawBaseOutbound = primary && typeof primary === 'object' ? deepClone(primary) : null;

    const proto = normalizeProtocol(primary?.protocol || profile.protocol);
    base.protocol = proto;
    const settings = primary?.settings || {};

    // Extract protocol & auth fields (both flat Xray v26 and legacy nested vnext/servers)
    if (proto === 'vless') {
      const vn = settings.vnext?.[0];
      const u = vn?.users?.[0];
      base.server = settings.address || vn?.address || base.server;
      base.port = Number(settings.port ?? vn?.port ?? base.port) || 443;
      base.uuid = settings.id || u?.id || '';
      base.encryption = settings.encryption || u?.encryption || 'none';
      base.flow = settings.flow || u?.flow || '';
    } else if (proto === 'vmess') {
      const vn = settings.vnext?.[0];
      const u = vn?.users?.[0];
      base.server = settings.address || vn?.address || base.server;
      base.port = Number(settings.port ?? vn?.port ?? base.port) || 443;
      base.uuid = settings.id || u?.id || '';
      base.method = settings.security || u?.security || 'auto';
    } else if (proto === 'trojan') {
      const srv = settings.servers?.[0];
      base.server = settings.address || srv?.address || base.server;
      base.port = Number(settings.port ?? srv?.port ?? base.port) || 443;
      base.password = settings.password || srv?.password || '';
    } else if (proto === 'shadowsocks') {
      const srv = settings.servers?.[0];
      base.server = settings.address || srv?.address || base.server;
      base.port = Number(settings.port ?? srv?.port ?? base.port) || 8388;
      base.method = settings.method || settings.cipher || srv?.method || 'aes-256-gcm';
      base.password = settings.password || srv?.password || '';
      base.uot = Boolean(settings.uot ?? srv?.uot ?? false);
    } else if (proto === 'socks' || proto === 'http') {
      const srv = settings.servers?.[0];
      const usr = srv?.users?.[0];
      base.server = settings.address || srv?.address || base.server;
      base.port = Number(settings.port ?? srv?.port ?? base.port) || (proto === 'socks' ? 1080 : 8080);
      base.username = settings.user ?? usr?.user ?? '';
      base.password = settings.pass ?? usr?.pass ?? '';
    } else if (proto === 'hysteria') {
      base.server = settings.address || base.server;
      base.port = Number(settings.port ?? base.port) || 443;
    } else if (proto === 'masque') {
      base.server = settings.address || base.server;
      base.port = Number(settings.port ?? base.port) || 443;
      if (Array.isArray(settings.remoteDNS)) {
        base.masqueRemoteDns = settings.remoteDNS.join(',');
      }
    } else if (proto === 'wireguard') {
      base.wgSecretKey = settings.secretKey || '';
      if (Array.isArray(settings.address)) {
        base.wgAddress = settings.address.join(',');
      }
      base.wgMtu = Number(settings.mtu || 1420);
      if (Array.isArray(settings.reserved)) {
        base.wgReserved = settings.reserved.join(',');
      }
      const peer = settings.peers?.[0];
      if (peer) {
        base.wgPublicKey = peer.publicKey || '';
        base.wgPreSharedKey = peer.preSharedKey || '';
        base.wgKeepAlive = Number(peer.keepAlive || 0);
        if (peer.endpoint) {
          const lastColon = peer.endpoint.lastIndexOf(':');
          if (lastColon > 0) {
            base.server = peer.endpoint.slice(0, lastColon).replace(/^\[|\]$/g, '');
            base.port = Number(peer.endpoint.slice(lastColon + 1)) || 51820;
          } else {
            base.server = peer.endpoint;
          }
        }
      }
    }

    // StreamSettings
    const ss = primary?.streamSettings || {};
    base.network = normalizeNetwork(ss.network, proto);
    const secStr = String(ss.security || 'none').toLowerCase();
    base.security = secStr === 'tls' || secStr === 'reality' ? secStr : 'none';

    // Transport details
    const rawSettings = ss.rawSettings || ss.tcpSettings;
    if (rawSettings?.header?.type === 'http') {
      base.headerType = 'http';
      const reqPath = rawSettings.header.request?.path;
      const reqHost = rawSettings.header.request?.headers?.Host;
      base.path = Array.isArray(reqPath) ? reqPath.join(',') : reqPath || '/';
      base.hostHeader = Array.isArray(reqHost) ? reqHost.join(',') : reqHost || '';
    }

    if (ss.wsSettings) {
      base.path = ss.wsSettings.path || '/';
      base.hostHeader = ss.wsSettings.host || ss.wsSettings.headers?.Host || '';
      base.wsHeartbeat = Number(ss.wsSettings.heartbeatPeriod || 0);
    }

    if (ss.httpupgradeSettings) {
      base.path = ss.httpupgradeSettings.path || '/';
      base.hostHeader = ss.httpupgradeSettings.host || '';
    }

    const xhttp = ss.xhttpSettings || ss.splithttpSettings;
    if (xhttp) {
      base.path = xhttp.path || '/';
      base.hostHeader = xhttp.host || '';
      base.xhttpMode = xhttp.mode || 'auto';
      if (xhttp.extra) {
        base.xhttpExtraJson =
          typeof xhttp.extra === 'string' ? xhttp.extra : JSON.stringify(xhttp.extra, null, 2);
      }
    }

    if (ss.grpcSettings) {
      base.serviceName = ss.grpcSettings.serviceName || '';
      base.path = base.serviceName;
      base.grpcAuthority = ss.grpcSettings.authority || '';
      base.grpcMultiMode = Boolean(ss.grpcSettings.multiMode);
    }

    if (ss.kcpSettings) {
      base.kcpMtu = Number(ss.kcpSettings.mtu || 1350);
      base.kcpTti = Number(ss.kcpSettings.tti || 50);
    }

    if (ss.hysteriaSettings) {
      base.password = ss.hysteriaSettings.auth || base.password;
    }

    // Security details
    if (base.security === 'tls' && ss.tlsSettings) {
      base.serverName = ss.tlsSettings.serverName || '';
      base.fingerprint = ss.tlsSettings.fingerprint || 'chrome';
      if (Array.isArray(ss.tlsSettings.alpn)) {
        base.alpn = ss.tlsSettings.alpn.join(',');
      }
      base.echConfigList = ss.tlsSettings.echConfigList || '';
      base.pinnedPeerCertSha256 = ss.tlsSettings.pinnedPeerCertSha256 || '';
      base.verifyPeerCertByName = ss.tlsSettings.verifyPeerCertByName || '';
    } else if (base.security === 'reality' && ss.realitySettings) {
      base.serverName = ss.realitySettings.serverName || '';
      base.fingerprint = ss.realitySettings.fingerprint || 'chrome';
      base.publicKey = ss.realitySettings.publicKey || ss.realitySettings.password || '';
      base.shortId = ss.realitySettings.shortId || '';
      base.spiderX = ss.realitySettings.spiderX || '';
      base.mldsa65Verify = ss.realitySettings.mldsa65Verify || '';
    }

    // FinalMask (Hysteria2 + Fragment + Noise + Raw)
    if (ss.finalmask) {
      base.finalMaskJson = JSON.stringify(ss.finalmask, null, 2);

      if (Array.isArray(ss.finalmask.tcp)) {
        const frag = ss.finalmask.tcp.find((m: any) => m?.type === 'fragment');
        if (frag?.settings) {
          base.fragmentMode = 'finalmask';
          base.fragmentPackets = frag.settings.packets || 'tlshello';
          base.fragmentLength = frag.settings.length || '100-200';
          base.fragmentDelay = frag.settings.delay || frag.settings.interval || '10-20';
        }
      }

      if (Array.isArray(ss.finalmask.udp)) {
        for (const u of ss.finalmask.udp) {
          if (u?.type === 'salamander' && u.settings) {
            base.hy2ObfsPassword = u.settings.password || '';
          } else if (u?.type === 'udphop' && u.settings) {
            base.hy2Ports =
              typeof u.settings.remotePorts === 'string'
                ? u.settings.remotePorts
                : u.settings.port || '';
            base.hy2HopInterval = Number(u.settings.interval || 30);
          } else if (u?.type === 'noise' && u.settings?.noise?.[0]) {
            base.noiseEnabled = true;
            const n0 = u.settings.noise[0];
            if (n0.type) {
              base.noiseType = n0.type;
              base.noisePacket = String(n0.packet || '');
            } else {
              base.noiseType = 'rand';
              base.noisePacket = String(n0.rand || '10-20');
            }
            base.noiseDelay = String(n0.delay || '10-16');
          }
        }
      }

      if (ss.finalmask.quicParams) {
        base.hy2UpMbps = ss.finalmask.quicParams.brutalUp || '';
        base.hy2DownMbps = ss.finalmask.quicParams.brutalDown || '';
      }
    }

    // Check legacy dialerProxy fragment outbound in rootContainer
    const dialerTag = ss.sockopt?.dialerProxy || '';
    base.dialerProxy = dialerTag;
    if (rootContainer?.outbounds && dialerTag) {
      const fragOut = rootContainer.outbounds.find(
        (o: any) => o?.tag === dialerTag && o?.protocol === 'freedom' && o?.settings?.fragment
      );
      if (fragOut) {
        base.fragmentMode = 'legacy_dialer';
        base.fragmentPackets = fragOut.settings.fragment.packets || 'tlshello';
        base.fragmentLength = fragOut.settings.fragment.length || '100-200';
        base.fragmentDelay = fragOut.settings.fragment.interval || '10-20';
      }
    }

    // Sockopt & Mux
    if (ss.sockopt) {
      base.tcpFastOpen = Boolean(ss.sockopt.tcpFastOpen);
      base.tcpKeepAliveInterval = Number(ss.sockopt.tcpKeepAliveInterval || 0);
      base.tcpCongestion = ss.sockopt.tcpCongestion || '';
      base.domainStrategy = ss.sockopt.domainStrategy || '';
    }
    if (primary?.mux) {
      base.muxEnabled = Boolean(primary.mux.enabled);
      base.muxConcurrency = Number(primary.mux.concurrency || 8);
      base.muxXudpConcurrency = Number(primary.mux.xudpConcurrency || 16);
    }
  } catch (e) {
    console.error('Failed to parse outboundJson:', e);
  }

  return base;
}

