export type SupportedProtocol =
  | 'vless'
  | 'vmess'
  | 'trojan'
  | 'shadowsocks'
  | 'hysteria'
  | 'wireguard'
  | 'socks'
  | 'http'
  | 'masque'
  | 'freedom';

export type SupportedNetwork =
  | 'raw'
  | 'tcp'
  | 'xhttp'
  | 'httpupgrade'
  | 'ws'
  | 'grpc'
  | 'kcp'
  | 'hysteria'
  | 'masque';

export type SupportedSecurity = 'none' | 'tls' | 'reality';
export type FragmentPresetMode = 'none' | 'finalmask' | 'legacy_dialer';

export interface ProfileFormState {
  protocol: SupportedProtocol;
  name: string;
  server: string;
  port: number;

  // Auth / Protocol specific
  uuid: string;
  password: string;
  username: string;
  method: string; // SS cipher or VMess security
  encryption: string; // VLESS encryption ("none" or PQ/X25519 string)
  flow: string;
  uot: boolean;

  // WireGuard
  wgSecretKey: string;
  wgPublicKey: string;
  wgPreSharedKey: string;
  wgAddress: string;
  wgMtu: number;
  wgReserved: string;
  wgKeepAlive: number;

  // Hysteria2
  hy2ObfsPassword: string;
  hy2Ports: string;
  hy2HopInterval: number;
  hy2UpMbps: string;
  hy2DownMbps: string;

  // MASQUE
  masqueRemoteDns: string;

  // Transport
  network: SupportedNetwork;
  headerType: string; // none, http (for raw/tcp)
  path: string;
  hostHeader: string;
  serviceName: string;
  grpcAuthority: string;
  grpcMultiMode: boolean;
  xhttpMode: string;
  xhttpExtraJson: string;
  kcpMtu: number;
  kcpTti: number;
  wsHeartbeat: number;

  // Security
  security: SupportedSecurity;
  serverName: string;
  alpn: string;
  fingerprint: string;
  echConfigList: string;
  pinnedPeerCertSha256: string;
  verifyPeerCertByName: string;
  publicKey: string;
  shortId: string;
  spiderX: string;
  mldsa65Verify: string;

  // Anti-Censorship, Chaining, Mux & Sockopt
  chainProfileId: string;
  dialerProxy: string; // In-JSON dialerProxy tag
  fragmentMode: FragmentPresetMode;
  fragmentPackets: string;
  fragmentLength: string;
  fragmentDelay: string;
  noiseEnabled: boolean;
  noiseType: string; // rand | str | base64 | hex
  noisePacket: string;
  noiseDelay: string;
  finalMaskJson: string;

  muxEnabled: boolean;
  muxConcurrency: number;
  muxXudpConcurrency: number;
  tcpFastOpen: boolean;
  tcpKeepAliveInterval: number;
  tcpCongestion: string;
  domainStrategy: string;

  // Lossless preservation snapshots
  rawBaseOutbound: Record<string, any> | null;
  rawRootContainer: Record<string, any> | null;
}

export interface ProfileBadgeInfo {
  protocol: string;
  network?: string;
  security?: string;
  hasFragment: boolean;
  hasNoise: boolean;
  isChained: boolean;
}

