import React, { useState } from 'react';
import { AlertCircle, ChevronRight, Github } from '../../../icons';
import { toast } from '../../ui/Toaster';
import { openExternalUrl } from '../../../utils/platform';

/**
 * Community plugin request form targeting GitHub Issues.
 */
export const PluginRequestForm: React.FC = React.memo(() => {
  const [requestRepoUrl, setRequestRepoUrl] = useState<string>('');
  const [requestNotes, setRequestNotes] = useState<string>('');
  const [requestError, setRequestError] = useState<string>('');

  const handleSubmitPluginRequest = (e: React.FormEvent) => {
    e.preventDefault();
    setRequestError('');

    const trimmedUrl = requestRepoUrl.trim();
    const trimmedNotes = requestNotes.trim();
    if (!trimmedUrl) {
      setRequestError('Please enter a GitHub repository URL.');
      return;
    }

    let parsed: URL;
    try {
      parsed = new URL(trimmedUrl);
    } catch {
      setRequestError('Please enter a valid GitHub URL (e.g. https://github.com/owner/repo).');
      return;
    }

    const host = parsed.hostname.toLowerCase();
    if (
      (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') ||
      (host !== 'github.com' && host !== 'www.github.com')
    ) {
      setRequestError('URL must point to a GitHub repository (https://github.com/owner/repo).');
      return;
    }

    const segments = parsed.pathname.split('/').filter(Boolean);
    if (segments.length < 2) {
      setRequestError(
        'URL must include both owner and repository name (e.g. https://github.com/owner/repo).'
      );
      return;
    }

    if (!trimmedNotes) {
      setRequestError(
        'Please write a short description of what this plugin does and how BYP should use it.'
      );
      return;
    }

    const repoSlug = `${segments[0]}/${segments[1].replace(/\.git$/i, '')}`;
    const issueTitle = `[Plugin Request] ${repoSlug}`;
    const issueBody = [
      '### Plugin Repository',
      `https://github.com/${repoSlug}`,
      '',
      '### Description & Use Case',
      trimmedNotes,
    ].join('\n');

    const params = new URLSearchParams({
      labels: 'plugin-request',
      title: issueTitle,
      body: issueBody,
    });
    const issueUrl = `https://github.com/devlsam/Byp/issues/new?${params.toString()}`;

    if (!openExternalUrl(issueUrl)) {
      setRequestError('Could not open the browser automatically.');
      return;
    }

    setRequestRepoUrl('');
    setRequestNotes('');
    toast.success('GitHub Issue Opened', 'Review and submit your plugin request on GitHub.');
  };

  return (
    <form
      onSubmit={handleSubmitPluginRequest}
      className="modern-surface rounded-2xl border border-white/10 p-3.5 space-y-3 shrink-0"
    >
      <div className="flex items-start gap-2.5">
        <div className="w-8 h-8 rounded-xl bg-white/10 border border-white/15 flex items-center justify-center shrink-0">
          <Github className="w-4 h-4 text-white" />
        </div>
        <div className="min-w-0">
          <h3 className="text-xs font-semibold text-white">Request for New Plugin</h3>
          <p className="text-[10.5px] text-zinc-400 leading-snug mt-0.5">
            Share a GitHub repository and explain how it should integrate into BYP.
          </p>
        </div>
      </div>

      <div className="space-y-2.5">
        <div className="space-y-1">
          <label className="text-[10px] font-medium text-zinc-300 block">
            GitHub Repository URL
          </label>
          <input
            type="url"
            value={requestRepoUrl}
            onChange={(e) => {
              setRequestRepoUrl(e.target.value);
              if (requestError) setRequestError('');
            }}
            placeholder="https://github.com/owner/plugin-repo"
            className="w-full px-3 py-2 rounded-xl bg-[#0e1015] border border-white/10 focus:border-white/30 focus:outline-none text-[11px] font-mono text-white placeholder:text-zinc-600 transition-colors"
          />
        </div>

        <div className="space-y-1">
          <div className="flex items-center justify-between">
            <label className="text-[10px] font-medium text-zinc-300">Description</label>
            <span className="text-[9.5px] font-mono text-zinc-500 tabular-nums">
              {requestNotes.length}/1500
            </span>
          </div>
          <textarea
            rows={3}
            maxLength={1500}
            value={requestNotes}
            onChange={(e) => {
              setRequestNotes(e.target.value);
              if (requestError) setRequestError('');
            }}
            placeholder="Describe what this plugin or driver does and why it would be useful in BYP..."
            className="w-full px-3 py-2 rounded-xl bg-[#0e1015] border border-white/10 focus:border-white/30 focus:outline-none text-[11px] text-white placeholder:text-zinc-600 resize-none leading-relaxed transition-colors"
          />
        </div>
      </div>

      {requestError && (
        <div className="p-2.5 rounded-xl bg-rose-500/10 border border-rose-500/25 flex items-start gap-2 text-[10px] text-rose-200 leading-snug">
          <AlertCircle className="w-3.5 h-3.5 text-rose-300 shrink-0 mt-0.5" />
          <span>{requestError}</span>
        </div>
      )}

      <button
        type="submit"
        className="w-full py-2 px-3 rounded-xl bg-white hover:bg-zinc-200 text-black text-[11px] font-semibold flex items-center justify-center gap-1.5 cursor-pointer will-change-transform transition-transform duration-150 active:scale-[0.99]"
      >
        <Github className="w-3.5 h-3.5 text-black" />
        <span>Request on GitHub</span>
        <ChevronRight className="w-3 h-3 text-black stroke-[2.5]" />
      </button>
    </form>
  );
});

PluginRequestForm.displayName = 'PluginRequestForm';

