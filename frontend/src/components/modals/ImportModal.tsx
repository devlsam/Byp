import React, { useState, useRef } from 'react';
import { X, Edit, FileImport } from '../../icons';
import { toast } from '../ui/Toaster';
import { readClipboardText } from '../../utils/platform';

interface ImportModalProps {
  initialText?: string;
  onClose: () => void;
  onImportText: (text: string) => Promise<void>;
  onOpenCreateCustom: () => void;
}

/**
 * Modal to import configurations from manual text, files (.json/.conf/.txt), share links, or clipboard.
 */
export const ImportModal: React.FC<ImportModalProps> = ({
  initialText = '',
  onClose,
  onImportText,
  onOpenCreateCustom,
}) => {
  const [importText, setImportText] = useState<string>(initialText);
  const [importLoading, setImportLoading] = useState<boolean>(false);
  const [importError, setImportError] = useState<string>('');
  const fileInputRef = useRef<HTMLInputElement>(null);

  const handleImport = async () => {
    if (!importText.trim() || importLoading) return;
    setImportLoading(true);
    setImportError('');
    try {
      await onImportText(importText);
      setImportText('');
      onClose();
    } catch (err: any) {
      const msg = err?.message || 'Failed to parse configurations';
      setImportError(msg);
      toast.error('Import Failed', msg);
    } finally {
      setImportLoading(false);
    }
  };

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      const content = typeof reader.result === 'string' ? reader.result : '';
      if (content.trim()) {
        setImportText(content);
        if (importError) setImportError('');
        toast.info('File Loaded', `Loaded "${file.name}". Click Import to add nodes.`);
      }
    };
    reader.readAsText(file);
    e.target.value = '';
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 backdrop-blur-md p-4">
      <div className="modern-surface rounded-3xl w-full max-w-md p-5 shadow-2xl border border-white/20">
        <div className="flex items-center justify-between pb-3 border-b border-white/10">
          <div>
            <span className="font-semibold text-xs text-white block">Add Configuration</span>
            <span className="text-[10px] text-zinc-400">
              Share links, Base64 subs, WireGuard .conf, or Xray JSON
            </span>
          </div>
          <button onClick={onClose} className="text-zinc-400 hover:text-white">
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="mt-3 space-y-3">
          <div className="flex flex-wrap gap-1">
            {['VLESS', 'VMess', 'Trojan', 'SS/2022', 'Hysteria2', 'WireGuard .conf', 'SOCKS/HTTP', 'Xray JSON'].map(
              (fmt) => (
                <span
                  key={fmt}
                  className="text-[9px] font-mono px-1.5 py-0.5 rounded bg-white/[0.05] border border-white/10 text-zinc-400"
                >
                  {fmt}
                </span>
              )
            )}
          </div>

          <textarea
            rows={6}
            value={importText}
            onChange={(e) => {
              setImportText(e.target.value);
              if (importError) setImportError('');
            }}
            placeholder="Paste vless://, hy2://, wg://, vmess://, trojan://, ss://, socks://, http://&#10;WireGuard [Interface] .conf, or full Xray JSON..."
            className="w-full p-3 bg-[#121317] border border-white/10 rounded-2xl text-xs font-mono font-normal text-white focus:outline-none focus:border-white/40 select-text"
          />
          {importError && <div className="text-[10px] font-medium text-rose-400">{importError}</div>}

          {/* Quick option to switch to Custom Builder */}
          <div className="p-2.5 rounded-xl bg-white/[0.03] border border-white/5 flex items-center justify-between">
            <span className="text-[11px] text-zinc-300">Want to build a custom node manually?</span>
            <button
              type="button"
              onClick={() => {
                onClose();
                onOpenCreateCustom();
              }}
              className="px-2.5 py-1 rounded-lg bg-white/10 hover:bg-white/20 text-white text-[10px] font-semibold transition flex items-center space-x-1"
            >
              <Edit className="w-3.5 h-3.5 text-zinc-300" />
              <span>Custom Builder</span>
            </button>
          </div>

          <input
            ref={fileInputRef}
            type="file"
            accept=".json,.conf,.txt"
            onChange={handleFileChange}
            className="hidden"
          />

          <div className="flex justify-between items-center pt-1 gap-2">
            <div className="flex items-center space-x-1.5">
              <button
                type="button"
                onClick={async () => {
                  try {
                    const t = await readClipboardText();
                    if (t) setImportText(t);
                  } catch {
                    // Ignore clipboard read denials
                  }
                }}
                className="px-2.5 py-1.5 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] text-zinc-300 text-[11px] font-medium border border-white/10 transition"
              >
                Paste
              </button>
              <button
                type="button"
                onClick={() => fileInputRef.current?.click()}
                className="px-2.5 py-1.5 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] text-zinc-300 text-[11px] font-medium border border-white/10 transition flex items-center space-x-1"
              >
                <FileImport className="w-3 h-3" />
                <span>File</span>
              </button>
            </div>
            <div className="flex space-x-2">
              <button
                onClick={onClose}
                className="px-3.5 py-1.5 rounded-xl bg-white/10 text-white text-xs font-medium hover:bg-white/20 transition"
              >
                Cancel
              </button>
              <button
                onClick={handleImport}
                disabled={importLoading || !importText.trim()}
                className="px-4 py-1.5 rounded-xl bg-white text-black text-xs font-semibold hover:bg-slate-200 transition disabled:opacity-40"
              >
                {importLoading ? '...' : 'Import'}
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
