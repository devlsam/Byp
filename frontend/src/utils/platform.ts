import type React from 'react';
import { Browser, Clipboard } from '@wailsio/runtime';

export const WAILS_DRAG_STYLE: React.CSSProperties = {
  ['--wails-draggable' as any]: 'drag',
  ['--wails-non-client-region' as any]: 'caption',
  ['-webkit-app-region' as any]: 'drag',
};

/**
 * Initiates a frameless Wails window drag on primary mouse press when not clicking an interactive element.
 */
export function startWindowDrag(e: React.MouseEvent, ignoreSelector?: string): void {
  if (e.button !== 0) return;
  if (ignoreSelector && (e.target as HTMLElement).closest(ignoreSelector)) return;
  try {
    (window as any).chrome?.webview?.postMessage?.('wails:drag');
  } catch {
    // Ignore outside WebView2 host
  }
}

/**
 * Opens an external URL via Wails Browser runtime with window.open fallback.
 */
export function openExternalUrl(url: string): boolean {
  try {
    Browser.OpenURL(url);
    return true;
  } catch {
    try {
      window.open(url, '_blank');
      return true;
    } catch (err) {
      console.error('Failed to open external URL:', err);
      return false;
    }
  }
}

/**
 * Reads plain text from clipboard via Wails runtime with Web Clipboard API fallback.
 */
export async function readClipboardText(): Promise<string> {
  try {
    return await Clipboard.Text();
  } catch {
    return await navigator.clipboard.readText();
  }
}

/**
 * Copies plain text to clipboard via Wails runtime with Web Clipboard API fallback.
 */
export async function copyText(text: string): Promise<boolean> {
  try {
    await Clipboard.SetText(text);
    return true;
  } catch {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      return false;
    }
  }
}

