import React from 'react';

export const FIELD_LABEL_CLS = 'text-[11px] font-medium text-zinc-400 block mb-1';
export const FIELD_INPUT_CLS =
  'w-full modern-surface rounded-xl px-3 py-2 text-xs text-white font-mono focus:outline-none focus:border-white/30';
export const FIELD_SELECT_CLS =
  'w-full modern-surface rounded-xl px-3 py-2 text-xs text-white bg-[#181a20] focus:outline-none focus:border-white/30';

interface TextFieldProps {
  label: React.ReactNode;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  mono?: boolean;
  className?: string;
}

export const TextField: React.FC<TextFieldProps> = ({
  label,
  value,
  onChange,
  placeholder,
  mono = true,
  className,
}) => (
  <div className={className}>
    <label className={FIELD_LABEL_CLS}>{label}</label>
    <input
      type="text"
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className={
        mono
          ? FIELD_INPUT_CLS
          : 'w-full modern-surface rounded-xl px-3 py-2 text-xs text-white focus:outline-none focus:border-white/30'
      }
      placeholder={placeholder}
    />
  </div>
);

interface NumberFieldProps {
  label: React.ReactNode;
  value: number;
  onChange: (value: number) => void;
  placeholder?: string;
  className?: string;
}

export const NumberField: React.FC<NumberFieldProps> = ({
  label,
  value,
  onChange,
  placeholder,
  className,
}) => (
  <div className={className}>
    <label className={FIELD_LABEL_CLS}>{label}</label>
    <input
      type="number"
      value={value}
      onChange={(e) => onChange(Number(e.target.value))}
      className={FIELD_INPUT_CLS}
      placeholder={placeholder}
    />
  </div>
);

export interface SelectOption {
  value: string;
  label: string;
}

interface SelectFieldProps {
  label: React.ReactNode;
  value: string;
  onChange: (value: string) => void;
  options: Array<string | SelectOption>;
  mono?: boolean;
  selectClassName?: string;
  className?: string;
}

export const SelectField: React.FC<SelectFieldProps> = ({
  label,
  value,
  onChange,
  options,
  mono = false,
  selectClassName,
  className,
}) => (
  <div className={className}>
    <label className={FIELD_LABEL_CLS}>{label}</label>
    <select
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className={
        selectClassName || (mono ? `${FIELD_SELECT_CLS} font-mono` : FIELD_SELECT_CLS)
      }
    >
      {options.map((opt) => {
        const val = typeof opt === 'string' ? opt : opt.value;
        const text = typeof opt === 'string' ? opt : opt.label;
        return (
          <option key={val} value={val}>
            {text}
          </option>
        );
      })}
    </select>
  </div>
);

interface CheckboxFieldProps {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}

export const CheckboxField: React.FC<CheckboxFieldProps> = ({ label, checked, onChange }) => (
  <label className="flex items-center space-x-2 text-xs text-zinc-300 cursor-pointer">
    <input
      type="checkbox"
      checked={checked}
      onChange={(e) => onChange(e.target.checked)}
      className="rounded border-white/20 bg-black/40 accent-white"
    />
    <span>{label}</span>
  </label>
);

