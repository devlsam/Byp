export interface TrafficStats {
  uploadSpeed: number;
  downloadSpeed: number;
  totalUpload: number;
  totalDownload: number;
}

export type AppTab = 'connect' | 'configs' | 'split' | 'tun_settings' | 'socks' | 'plugins' | 'app_settings';

export type AppSplitTarget = 'vpn' | 'direct' | 'ghost_lane';

export interface WireEndpoint {
  id: string;
  target: AppSplitTarget;
  x1: number;
  y1: number;
}

export interface WirePath {
  id: string;
  target: AppSplitTarget;
  pathD: string;
}

export interface VisualAppInfo {
  name: string;
  iconType: 'chat' | 'game' | 'browser' | 'music' | 'code' | 'default';
}

export interface DnsPreset {
  id: string;
  name: string;
  primary: string;
  secondary: string;
  tag: string;
}

export interface PopularPreset {
  id: string;
  name: string;
  exe: string;
  icon: React.ComponentType<{ className?: string }>;
}
