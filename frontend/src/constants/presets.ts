import { Headphones, Zap, Globe, Gamepad, BoxesPacking, ObjectUngroup, Cpu, Sliders, PuzzlePiece, Settings as SettingsIcon } from '../icons';
import type { DnsPreset, PopularPreset } from '../types';

export const POPULAR_PRESETS: PopularPreset[] = [
  { id: 'discord', name: 'Discord', exe: 'Discord.exe', icon: Headphones },
  { id: 'telegram', name: 'Telegram', exe: 'Telegram.exe', icon: Zap },
  { id: 'chrome', name: 'Chrome', exe: 'chrome.exe', icon: Globe },
  { id: 'steam', name: 'Steam', exe: 'steam.exe', icon: Gamepad },
];

export const DNS_PRESETS: DnsPreset[] = [
  {
    id: 'cloudflare',
    name: 'Cloudflare',
    primary: '1.1.1.1',
    secondary: '1.0.0.1',
    tag: 'Default',
  },
  {
    id: 'google',
    name: 'Google',
    primary: '8.8.8.8',
    secondary: '8.8.4.4',
    tag: 'Global',
  },
  {
    id: 'shecan',
    name: 'Shecan',
    primary: '178.22.122.100',
    secondary: '185.51.200.2',
    tag: 'شکن',
  },
  {
    id: 'electro',
    name: 'Electro',
    primary: '78.157.42.101',
    secondary: '78.157.42.100',
    tag: 'الکترو',
  },
  {
    id: 'quad9',
    name: 'Quad9',
    primary: '9.9.9.9',
    secondary: '149.112.112.112',
    tag: 'Security',
  },
  {
    id: 'custom',
    name: 'Custom DNS',
    primary: '',
    secondary: '',
    tag: 'Manual',
  },
];

export const NAV_TABS = [
  { id: 'connect', icon: Zap, label: 'Connect & Stats', shortLabel: 'Dashboard', shortcut: '1' },
  { id: 'configs', icon: BoxesPacking, label: 'Configs & Nodes', shortLabel: 'Configs', shortcut: '2' },
  { id: 'split', icon: ObjectUngroup, label: 'Split Tunnel', shortLabel: 'Split Tunnel', shortcut: '3' },
  { id: 'socks', icon: Sliders, label: 'Inbound & Network', shortLabel: 'Proxy & Mode', shortcut: '4' },
  { id: 'tun_settings', icon: Cpu, label: 'TUN Settings', shortLabel: 'TUN Settings', shortcut: '5' },
  { id: 'plugins', icon: PuzzlePiece, label: 'Plugins & Drivers', shortLabel: 'Plugins', shortcut: '6' },
  { id: 'app_settings', icon: SettingsIcon, label: 'App Settings', shortLabel: 'Settings', shortcut: '7' },
] as const;
