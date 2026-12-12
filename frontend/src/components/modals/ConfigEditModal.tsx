import React, { useState } from 'react';
import { AppService } from '../../../bindings/changeme';
import type { Profile } from '../../../bindings/changeme/internal/storage/models';
import { Edit, X, Wrench, Sliders, FileCode, Layers } from '../../icons';
import {
  buildOutboundFromForm,
  createEmptyProfileForm,
  parseOutboundToForm,
  type ProfileFormState,
} from '../../utils/profileParser';
import { toast } from '../ui/Toaster';
import { BasicProtocolTab } from './config-editor/BasicProtocolTab';
import { TransportSecurityTab } from './config-editor/TransportSecurityTab';
import { AntiCensorChainTab } from './config-editor/AntiCensorChainTab';
import { RawJsonTab } from './config-editor/RawJsonTab';

type EditorTab = 'core' | 'transport' | 'anticensor' | 'json';

interface ConfigEditModalProps {
  profile: Profile | null;
  allProfiles: Profile[];
  onClose: () => void;
  onSaveProfile: (updated: Profile, isNew: boolean) => Promise<void>;
}

function getInitialRawJson(profile: Profile | null, initialForm: ProfileFormState): string {
  if (profile?.outboundJson) {
    try {
      return JSON.stringify(JSON.parse(profile.outboundJson), null, 2);
    } catch {
      return profile.outboundJson;
    }
  }
  return buildOutboundFromForm(initialForm).outboundJson;
}

/**
 * Full-featured 4-tab editor for creating and modifying Xray v26 / WireGuard / Hysteria2 / Multi-Outbound configurations.
 */
export const ConfigEditModal: React.FC<ConfigEditModalProps> = ({
  profile,
  allProfiles,
  onClose,
  onSaveProfile,
}) => {
  const isNew = profile === null;
  const [activeTab, setActiveTab] = useState<EditorTab>('core');
  const [form, setForm] = useState<ProfileFormState>(() =>
    profile ? parseOutboundToForm(profile) : createEmptyProfileForm('vless')
  );
  const [rawJson, setRawJson] = useState<string>(() => getInitialRawJson(profile, form));
  const [saving, setSaving] = useState(false);

  const buildTempProfile = (jsonStr: string): Profile => ({
    id: profile?.id || '',
    name: form.name,
    protocol: form.protocol,
    server: form.server,
    port: form.port,
    rawLink: profile?.rawLink || '',
    outboundJson: jsonStr,
    chainProfileId: form.chainProfileId,
    ping: profile?.ping ?? -1,
    subscriptionId: profile?.subscriptionId || '',
    createdAt: profile?.createdAt || '',
  });

  const handleSwitchTab = (nextTab: EditorTab) => {
    if (activeTab !== 'json' && nextTab === 'json') {
      setRawJson(buildOutboundFromForm(form).outboundJson);
    } else if (activeTab === 'json' && nextTab !== 'json') {
      try {
        JSON.parse(rawJson);
        const reparsed = parseOutboundToForm(buildTempProfile(rawJson));
        setForm({ ...reparsed, name: form.name || reparsed.name });
      } catch {
        // Keep current form if JSON isn't valid yet
      }
    }
    setActiveTab(nextTab);
  };

  const handleSave = async () => {
    let finalOutboundJson = '';
    let finalProto = form.protocol;
    let finalServer = form.server;
    let finalPort = Number(form.port) || 443;

    if (activeTab === 'json') {
      let parsed: any;
      try {
        parsed = JSON.parse(rawJson);
      } catch (e: any) {
        toast.error('Invalid JSON', e?.message || 'Raw configuration is not valid JSON.');
        return;
      }

      const serialized = JSON.stringify(parsed);
      const meta = parseOutboundToForm(buildTempProfile(serialized));
      finalOutboundJson = serialized;
      finalProto = meta.protocol;
      finalServer = meta.server;
      finalPort = meta.port;
    } else {
      const built = buildOutboundFromForm(form);
      finalOutboundJson = built.outboundJson;
      finalProto = built.protocol as ProfileFormState['protocol'];
      finalServer = built.server;
      finalPort = built.port;
    }

    setSaving(true);
    try {
      const validation = await AppService.ValidateProfileJSON(finalOutboundJson);
      if (!validation.valid) {
        toast.error('Xray Rejected Config', validation.error || 'Invalid configuration');
        return;
      }

      const updated: Profile = {
        id: profile ? profile.id : '',
        name: form.name.trim() || `${finalProto}-node`,
        protocol: finalProto,
        server: finalServer,
        port: finalPort,
        rawLink: profile ? profile.rawLink : '',
        outboundJson: finalOutboundJson,
        chainProfileId: form.chainProfileId,
        ping: profile ? profile.ping : -1,
        subscriptionId: profile ? profile.subscriptionId : '',
        createdAt: profile ? profile.createdAt : new Date().toISOString(),
      };
      await onSaveProfile(updated, isNew);
      onClose();
    } catch (err: any) {
      toast.error('Save Failed', err?.message || 'Could not save profile');
    } finally {
      setSaving(false);
    }
  };

  const tabs: { id: EditorTab; label: string; icon: React.ReactNode }[] = [
    { id: 'core', label: 'Core', icon: <Wrench className="w-3 h-3 shrink-0" /> },
    { id: 'transport', label: 'Stream', icon: <Sliders className="w-3 h-3 shrink-0" /> },
    { id: 'anticensor', label: 'Mask', icon: <Layers className="w-3 h-3 shrink-0" /> },
    { id: 'json', label: 'JSON', icon: <FileCode className="w-3 h-3 shrink-0" /> },
  ];

  return (
    <div className="fixed inset-0 bg-black/75 backdrop-blur-sm z-50 flex items-center justify-center p-3">
      <div className="bg-[#181a20] border border-white/15 rounded-3xl w-full max-w-[460px] shadow-2xl overflow-hidden flex flex-col max-h-[92vh]">
        {/* Header */}
        <div className="px-4 py-3 border-b border-white/10 flex items-center justify-between bg-[#141519] shrink-0">
          <h3 className="text-sm font-semibold text-white flex items-center space-x-2">
            <Edit className="w-4 h-4 text-zinc-400" />
            <span>{isNew ? 'Create Custom Configuration' : 'Edit Configuration'}</span>
          </h3>
          <button onClick={onClose} className="text-zinc-400 hover:text-white p-1">
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Tab Bar */}
        <div className="px-4 pt-3 shrink-0">
          <div className="grid grid-cols-4 gap-1 bg-[#111216] p-1 rounded-xl border border-white/10">
            {tabs.map((tab) => (
              <button
                key={tab.id}
                type="button"
                onClick={() => handleSwitchTab(tab.id)}
                className={`py-1.5 px-1.5 rounded-lg text-[10.5px] font-semibold flex items-center justify-center gap-1 whitespace-nowrap transition-colors ${
                  activeTab === tab.id
                    ? 'bg-white text-black shadow-sm'
                    : 'text-zinc-400 hover:text-white'
                }`}
              >
                {tab.icon}
                <span>{tab.label}</span>
              </button>
            ))}
          </div>
        </div>

        {/* Scrollable Content */}
        <div className="p-4 overflow-y-auto flex-1">
          {activeTab === 'core' && <BasicProtocolTab form={form} setForm={setForm} />}
          {activeTab === 'transport' && <TransportSecurityTab form={form} setForm={setForm} />}
          {activeTab === 'anticensor' && (
            <AntiCensorChainTab
              form={form}
              setForm={setForm}
              allProfiles={allProfiles}
              currentProfileId={profile?.id}
            />
          )}
          {activeTab === 'json' && <RawJsonTab rawJson={rawJson} onChange={setRawJson} />}
        </div>

        {/* Footer */}
        <div className="px-5 py-3.5 border-t border-white/10 bg-[#141519] flex justify-end space-x-2.5 shrink-0">
          <button
            type="button"
            onClick={onClose}
            className="px-4 py-2 rounded-xl text-xs font-medium text-zinc-400 hover:text-white hover:bg-white/5"
          >
            Cancel
          </button>
          <button
            type="button"
            onClick={handleSave}
            disabled={saving}
            className="px-4 py-2 rounded-xl text-xs font-semibold bg-white text-black hover:bg-slate-200 disabled:opacity-50"
          >
            {saving ? 'Validating...' : isNew ? 'Create Node' : 'Save Changes'}
          </button>
        </div>
      </div>
    </div>
  );
};
