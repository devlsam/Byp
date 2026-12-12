import { deepClone, isUtilityOutbound, normalizeNetwork, normalizeProtocol } from './helpers';
import type { ProfileFormState } from './types';

/**
 * Non-destructively patches the primary outbound (or multi-outbound container) from form state.
 * Unknown/advanced fields in rawBaseOutbound / rawRootContainer are preserved cleanly.
 */
export function buildOutboundFromForm(form: ProfileFormState): {
  outboundJson: string;
  server: string;
  port: number;
  protocol: string;
} {
  const sameProto =
    form.rawBaseOutbound &&
    normalizeProtocol(form.rawBaseOutbound.protocol) === form.protocol;

  const ob: Record<string, any> = sameProto
    ? deepClone(form.rawBaseOutbound!)
    : { protocol: form.protocol, tag: form.name || `${form.protocol}-node`, settings: {} };

  ob.protocol = form.protocol;
  ob.tag = form.name.trim() || ob.tag || `${form.protocol}-node`;

  const prevSettings = sameProto && ob.settings && typeof ob.settings === 'object' ? ob.settings : {};
  const settings: Record<string, any> = deepClone(prevSettings);

  const effectivePort = Number(form.port) || 443;

  switch (form.protocol) {
    case 'vless': {
      delete settings.vnext;
      settings.address = form.server.trim();
      settings.port = effectivePort;
      settings.id = form.uuid.trim();
      settings.encryption = form.encryption.trim() || 'none';
      if (form.flow && form.flow !== 'none') {
        settings.flow = form.flow;
      } else {
        delete settings.flow;
      }
      break;
    }
    case 'vmess': {
      delete settings.vnext;
      settings.address = form.server.trim();
      settings.port = effectivePort;
      settings.id = form.uuid.trim();
      settings.security = form.method.trim() || 'auto';
      break;
    }
    case 'trojan': {
      delete settings.servers;
      settings.address = form.server.trim();
      settings.port = effectivePort;
      settings.password = form.password;
      break;
    }
    case 'shadowsocks': {
      delete settings.servers;
      settings.address = form.server.trim();
      settings.port = effectivePort;
      settings.method = form.method || 'aes-256-gcm';
      settings.password = form.password;
      settings.uot = form.uot;
      break;
    }
    case 'hysteria': {
      settings.version = 2;
      settings.address = form.server.trim();
      settings.port = effectivePort;
      break;
    }
    case 'socks':
    case 'http': {
      delete settings.servers;
      settings.address = form.server.trim();
      settings.port = effectivePort;
      if (form.username || form.password) {
        settings.user = form.username;
        settings.pass = form.password;
      } else {
        delete settings.user;
        delete settings.pass;
      }
      break;
    }
    case 'masque': {
      settings.address = form.server.trim();
      settings.port = effectivePort;
      const dnsList = form.masqueRemoteDns
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);
      if (dnsList.length > 0) settings.remoteDNS = dnsList;
      else delete settings.remoteDNS;
      break;
    }
    case 'wireguard': {
      settings.noKernelTun = true;
      settings.secretKey = form.wgSecretKey.trim();
      const addrs = form.wgAddress
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);
      settings.address = addrs.length > 0 ? addrs : ['172.16.0.2/32'];
      if (form.wgMtu > 0) settings.mtu = Number(form.wgMtu);
      const resArr = form.wgReserved
        .split(',')
        .map((s) => parseInt(s.trim(), 10))
        .filter((n) => !Number.isNaN(n) && n >= 0 && n <= 255);
      if (resArr.length > 0) settings.reserved = resArr;
      else delete settings.reserved;

      const host = form.server.trim();
      const ep =
        host.includes(':') && !host.startsWith('[')
          ? `[${host}]:${effectivePort}`
          : `${host}:${effectivePort}`;
      const prevPeer = Array.isArray(settings.peers) && settings.peers[0] ? settings.peers[0] : {};
      const peer: Record<string, any> = {
        ...prevPeer,
        publicKey: form.wgPublicKey.trim(),
        endpoint: ep,
      };
      if (form.wgPreSharedKey.trim()) peer.preSharedKey = form.wgPreSharedKey.trim();
      else delete peer.preSharedKey;
      if (form.wgKeepAlive > 0) peer.keepAlive = Number(form.wgKeepAlive);
      else delete peer.keepAlive;
      settings.peers = [peer];
      break;
    }
    case 'freedom': {
      if (form.domainStrategy) settings.domainStrategy = form.domainStrategy;
      break;
    }
  }
  ob.settings = settings;

  // StreamSettings (patch-merge preserving existing transport/mask keys)
  const ss: Record<string, any> = sameProto && ob.streamSettings ? deepClone(ob.streamSettings) : {};

  if (form.protocol !== 'wireguard' && form.protocol !== 'freedom') {
    const netType = normalizeNetwork(form.network, form.protocol);
    ss.network = netType;
    ss.security = form.security;

    const sni = form.serverName.trim() || form.server.trim();

    if (form.security === 'tls') {
      const tlsObj: Record<string, any> = deepClone(ss.tlsSettings || {});
      delete tlsObj.allowInsecure;
      if (sni) tlsObj.serverName = sni;
      if (form.fingerprint) tlsObj.fingerprint = form.fingerprint;
      const alpnArr = form.alpn
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);
      if (alpnArr.length > 0) tlsObj.alpn = alpnArr;
      else delete tlsObj.alpn;
      if (form.echConfigList.trim()) tlsObj.echConfigList = form.echConfigList.trim();
      else delete tlsObj.echConfigList;
      if (form.pinnedPeerCertSha256.trim()) tlsObj.pinnedPeerCertSha256 = form.pinnedPeerCertSha256.trim();
      else delete tlsObj.pinnedPeerCertSha256;
      if (form.verifyPeerCertByName.trim()) tlsObj.verifyPeerCertByName = form.verifyPeerCertByName.trim();
      else delete tlsObj.verifyPeerCertByName;
      ss.tlsSettings = tlsObj;
      delete ss.realitySettings;
    } else if (form.security === 'reality') {
      ss.realitySettings = {
        ...(ss.realitySettings || {}),
        serverName: sni,
        fingerprint: form.fingerprint || 'chrome',
        publicKey: form.publicKey.trim(),
        shortId: form.shortId.trim(),
        spiderX: form.spiderX.trim(),
        ...(form.mldsa65Verify.trim() ? { mldsa65Verify: form.mldsa65Verify.trim() } : {}),
      };
      if (!form.mldsa65Verify.trim()) delete ss.realitySettings.mldsa65Verify;
      delete ss.tlsSettings;
    } else {
      delete ss.tlsSettings;
      delete ss.realitySettings;
    }

    if (netType === 'raw' || netType === 'tcp') {
      if (form.headerType === 'http') {
        const paths = form.path
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean);
        const hosts = form.hostHeader
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean);
        ss.rawSettings = {
          ...(ss.rawSettings || ss.tcpSettings || {}),
          header: {
            type: 'http',
            request: {
              ...(paths.length > 0 ? { path: paths } : {}),
              ...(hosts.length > 0 ? { headers: { Host: hosts } } : {}),
            },
          },
        };
      } else if (ss.rawSettings?.header?.type === 'http') {
        delete ss.rawSettings;
      }
      delete ss.tcpSettings;
    } else if (netType === 'ws') {
      const wsObj: Record<string, any> = deepClone(ss.wsSettings || {});
      wsObj.path = form.path || '/';
      wsObj.host = form.hostHeader.trim() || sni;
      if (form.wsHeartbeat > 0) wsObj.heartbeatPeriod = Number(form.wsHeartbeat);
      else delete wsObj.heartbeatPeriod;
      ss.wsSettings = wsObj;
    } else if (netType === 'httpupgrade') {
      ss.httpupgradeSettings = {
        ...(ss.httpupgradeSettings || {}),
        path: form.path || '/',
        host: form.hostHeader.trim(),
      };
    } else if (netType === 'xhttp') {
      const xhObj: Record<string, any> = deepClone(ss.xhttpSettings || ss.splithttpSettings || {});
      xhObj.path = form.path || '/';
      xhObj.host = form.hostHeader.trim();
      xhObj.mode = form.xhttpMode || 'auto';
      if (form.xhttpExtraJson.trim()) {
        try {
          xhObj.extra = JSON.parse(form.xhttpExtraJson);
        } catch {
          // Keep previous extra if user is mid-typing invalid JSON
        }
      } else {
        delete xhObj.extra;
      }
      ss.xhttpSettings = xhObj;
      delete ss.splithttpSettings;
    } else if (netType === 'grpc') {
      ss.grpcSettings = {
        ...(ss.grpcSettings || {}),
        serviceName: (form.serviceName || form.path || '').trim(),
        authority: form.grpcAuthority.trim(),
        multiMode: form.grpcMultiMode,
      };
    } else if (netType === 'kcp') {
      ss.kcpSettings = {
        ...(ss.kcpSettings || {}),
        mtu: Number(form.kcpMtu) || 1350,
        tti: Number(form.kcpTti) || 50,
      };
    } else if (netType === 'hysteria') {
      ss.hysteriaSettings = {
        version: 2,
        auth: form.password,
      };
    }
  }

  // FinalMask: clearing finalMaskJson deletes custom entries, while preset toggles below populate fm when enabled
  let fm: Record<string, any> | null = null;
  if (form.finalMaskJson.trim()) {
    try {
      const parsedFm = JSON.parse(form.finalMaskJson);
      if (parsedFm && typeof parsedFm === 'object') {
        fm = parsedFm;
      }
    } catch {
      fm = ss.finalmask ? deepClone(ss.finalmask) : null;
    }
  }

  if (form.protocol === 'hysteria') {
    fm = fm || {};
    const existingUdp: any[] = Array.isArray(fm.udp)
      ? fm.udp.filter((u: any) => u?.type !== 'salamander' && u?.type !== 'udphop')
      : [];
    if (form.hy2ObfsPassword.trim()) {
      existingUdp.push({
        type: 'salamander',
        settings: { password: form.hy2ObfsPassword.trim() },
      });
    }
    if (form.hy2Ports.trim()) {
      existingUdp.push({
        type: 'udphop',
        settings: {
          mode: 'intervalLocal,intervalRemote',
          remotePorts: form.hy2Ports.trim(),
          interval: Math.max(5, Number(form.hy2HopInterval) || 30),
        },
      });
    }
    if (existingUdp.length > 0) fm.udp = existingUdp;
    else delete fm.udp;

    if (form.hy2UpMbps.trim() || form.hy2DownMbps.trim()) {
      fm.quicParams = {
        ...(fm.quicParams || {}),
        congestion: 'brutal',
        ...(form.hy2UpMbps.trim() ? { brutalUp: form.hy2UpMbps.trim() } : {}),
        ...(form.hy2DownMbps.trim() ? { brutalDown: form.hy2DownMbps.trim() } : {}),
      };
    } else {
      delete fm.quicParams;
    }
  }

  if (form.fragmentMode === 'finalmask') {
    fm = fm || {};
    const existingTcp: any[] = Array.isArray(fm.tcp)
      ? fm.tcp.filter((m: any) => m?.type !== 'fragment')
      : [];
    existingTcp.push({
      type: 'fragment',
      settings: {
        packets: form.fragmentPackets.trim() || 'tlshello',
        length: form.fragmentLength.trim() || '100-200',
        delay: form.fragmentDelay.trim() || '10-20',
      },
    });
    fm.tcp = existingTcp;
  } else if (fm?.tcp) {
    const filteredTcp = fm.tcp.filter((m: any) => m?.type !== 'fragment');
    if (filteredTcp.length > 0) fm.tcp = filteredTcp;
    else delete fm.tcp;
  }

  if (form.noiseEnabled) {
    fm = fm || {};
    const existingUdp: any[] = Array.isArray(fm.udp)
      ? fm.udp.filter((m: any) => m?.type !== 'noise')
      : [];
    const item: Record<string, any> =
      form.noiseType === 'rand'
        ? { rand: form.noisePacket.trim() || '10-20', delay: form.noiseDelay.trim() || '10-16' }
        : {
            type: form.noiseType || 'str',
            packet: form.noisePacket || 'hello',
            delay: form.noiseDelay.trim() || '10-16',
          };
    existingUdp.push({
      type: 'noise',
      settings: {
        reset: '0',
        noise: [item],
      },
    });
    fm.udp = existingUdp;
  } else if (fm?.udp) {
    const filteredUdp = fm.udp.filter((m: any) => m?.type !== 'noise');
    if (filteredUdp.length > 0) fm.udp = filteredUdp;
    else delete fm.udp;
  }

  if (fm && Object.keys(fm).length > 0) {
    ss.finalmask = fm;
  } else {
    delete ss.finalmask;
  }

  // Sockopt
  const sockopt: Record<string, any> = deepClone(ss.sockopt || {});
  if (form.fragmentMode === 'legacy_dialer') {
    sockopt.dialerProxy = 'fragment';
  } else if (form.dialerProxy.trim() && form.dialerProxy !== 'fragment') {
    sockopt.dialerProxy = form.dialerProxy.trim();
  } else {
    delete sockopt.dialerProxy;
  }

  if (form.tcpFastOpen) sockopt.tcpFastOpen = true;
  else delete sockopt.tcpFastOpen;
  if (form.tcpKeepAliveInterval > 0) sockopt.tcpKeepAliveInterval = Number(form.tcpKeepAliveInterval);
  else delete sockopt.tcpKeepAliveInterval;
  if (form.tcpCongestion.trim()) sockopt.tcpCongestion = form.tcpCongestion.trim();
  else delete sockopt.tcpCongestion;
  if (form.domainStrategy.trim()) sockopt.domainStrategy = form.domainStrategy.trim();
  else delete sockopt.domainStrategy;

  if (Object.keys(sockopt).length > 0) ss.sockopt = sockopt;
  else delete ss.sockopt;

  if (Object.keys(ss).length > 0) {
    ob.streamSettings = ss;
  } else {
    delete ob.streamSettings;
  }

  // Mux
  if (form.muxEnabled && !['wireguard', 'hysteria', 'masque', 'freedom'].includes(form.protocol)) {
    ob.mux = {
      enabled: true,
      concurrency: Number(form.muxConcurrency) || 8,
      xudpConcurrency: Number(form.muxXudpConcurrency) || 16,
    };
  } else {
    delete ob.mux;
  }

  let finalDoc: Record<string, any> = ob;
  if (form.fragmentMode === 'legacy_dialer' || form.rawRootContainer) {
    const baseOutbounds: any[] = form.rawRootContainer?.outbounds
      ? deepClone(form.rawRootContainer.outbounds)
      : [ob];

    const primaryIdx = baseOutbounds.findIndex((o: any) => !isUtilityOutbound(o));
    if (primaryIdx >= 0) baseOutbounds[primaryIdx] = ob;
    else baseOutbounds.unshift(ob);

    const withoutFrag = baseOutbounds.filter(
      (o: any) => !(o?.tag === 'fragment' && o?.protocol === 'freedom')
    );
    if (form.fragmentMode === 'legacy_dialer') {
      withoutFrag.push({
        tag: 'fragment',
        protocol: 'freedom',
        settings: {
          domainStrategy: 'AsIs',
          fragment: {
            packets: form.fragmentPackets.trim() || 'tlshello',
            length: form.fragmentLength.trim() || '100-200',
            interval: form.fragmentDelay.trim() || '10-20',
          },
        },
      });
    }

    if (form.rawRootContainer) {
      const container = deepClone(form.rawRootContainer);
      container.outbounds = withoutFrag;
      finalDoc = container;
    } else if (withoutFrag.length > 1) {
      finalDoc = { outbounds: withoutFrag };
    }
  }

  return {
    outboundJson: JSON.stringify(finalDoc, null, 2),
    server: form.server.trim(),
    port: effectivePort,
    protocol: form.protocol,
  };
}

