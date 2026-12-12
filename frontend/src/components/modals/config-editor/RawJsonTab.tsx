import React, { useState } from 'react';
import { AppService } from '../../../../bindings/changeme';
import { CheckCircle, AlertCircle, Copy } from '../../../icons';
import { copyText } from '../../../utils/platform';
import { toast } from '../../ui/Toaster';

interface RawJsonTabProps {
  rawJson: string;
  onChange: (next: string) => void;
}

export const RawJsonTab: React.FC<RawJsonTabProps> = ({ rawJson, onChange }) => {
  const [validating, setValidating] = useState(false);
  const [validation, setValidation] = useState<{
    valid: boolean;
    message: string;
  } | null>(null);

  const handleValidate = async () => {
    setValidating(true);
    try {
      const res = await AppService.ValidateProfileJSON(rawJson);
      if (res.valid) {
        setValidation({
          valid: true,
          message: `Valid Xray config${res.summary ? `: ${res.summary}` : ''}`,
        });
      } else {
        setValidation({
          valid: false,
          message: res.error || 'Configuration rejected by Xray-core',
        });
      }
    } catch (err: any) {
      setValidation({
        valid: false,
        message: err?.message || 'Validation failed',
      });
    } finally {
      setValidating(false);
    }
  };

  const handleFormat = () => {
    try {
      const parsed = JSON.parse(rawJson);
      onChange(JSON.stringify(parsed, null, 2));
      setValidation(null);
    } catch (err: any) {
      setValidation({ valid: false, message: `JSON syntax error: ${err?.message || 'invalid JSON'}` });
    }
  };

  const handleCopy = async () => {
    if (await copyText(rawJson)) {
      toast.success('Copied', 'Outbound JSON copied to clipboard.');
    }
  };

  return (
    <div className="space-y-2.5 flex flex-col h-full">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] font-medium text-zinc-400 whitespace-nowrap truncate">
          Outbound JSON
        </span>
        <div className="flex items-center space-x-1.5 shrink-0">
          <button
            type="button"
            onClick={handleFormat}
            className="px-2 py-1 rounded-lg bg-white/[0.06] hover:bg-white/[0.12] text-zinc-300 text-[10px] font-medium border border-white/10 whitespace-nowrap shrink-0"
          >
            Format
          </button>
          <button
            type="button"
            onClick={handleCopy}
            className="px-2 py-1 rounded-lg bg-white/[0.06] hover:bg-white/[0.12] text-zinc-300 text-[10px] font-medium border border-white/10 flex items-center space-x-1 whitespace-nowrap shrink-0"
          >
            <Copy className="w-3 h-3" />
            <span>Copy</span>
          </button>
          <button
            type="button"
            onClick={handleValidate}
            disabled={validating}
            className="px-2.5 py-1 rounded-lg bg-white text-black hover:bg-slate-200 text-[10px] font-semibold whitespace-nowrap shrink-0"
          >
            {validating ? 'Checking...' : 'Validate'}
          </button>
        </div>
      </div>

      {validation && (
        <div
          className={`px-3 py-2 rounded-xl border text-[11px] flex items-start space-x-2 ${
            validation.valid
              ? 'bg-emerald-500/10 border-emerald-500/25 text-emerald-300'
              : 'bg-rose-500/10 border-rose-500/25 text-rose-300'
          }`}
        >
          {validation.valid ? (
            <CheckCircle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
          ) : (
            <AlertCircle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
          )}
          <span className="font-mono break-all leading-snug">{validation.message}</span>
        </div>
      )}

      <textarea
        value={rawJson}
        onChange={(e) => {
          onChange(e.target.value);
          if (validation) setValidation(null);
        }}
        rows={14}
        spellCheck={false}
        className="w-full modern-surface rounded-xl p-3 text-[11px] text-zinc-300 font-mono focus:outline-none focus:border-white/30 resize-none leading-relaxed"
        placeholder="{ ... }"
      />
    </div>
  );
};

