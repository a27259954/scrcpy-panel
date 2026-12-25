import { Button, Combobox, Input, Option as ComboOption, Select, Switch, Tooltip } from "@fluentui/react-components";
import { FolderOpen16Regular } from "@fluentui/react-icons";
import { memo, useId, useState } from "react";
import { type Option, Panel, type Values } from "../api";
import { optionHint, optionLabel, useMessages, valueLabel } from "../i18n";
import { type Choice, useLookup } from "../lookup";

const maxChoices = 200;

interface FieldProps {
  option: Option;
  values: Values;
  inactive: boolean;
  invalid: boolean;
  onChange: (key: string, value: string) => void;
}

interface ControlProps {
  id: string;
  option: Option;
  value: string;
  values: Values;
  disabled: boolean;
  invalid: boolean;
  onChange: (value: string) => void;
}

export const OptionField = memo(function OptionField({ option, values, inactive, invalid, onChange }: FieldProps) {
  const t = useMessages();
  const id = useId();
  const hint = optionHint(t, option.key);
  const Control = controlFor(option);
  const flag = option.key.startsWith("vd-") && option.key !== "vd-name" ? "--new-display" : `--${option.key}`;

  return (
    <div className="field" data-inactive={inactive || undefined}>
      <Tooltip
        relationship="description"
        positioning="above-start"
        content={{ children: <>{hint && <div className="hint">{hint}</div>}<code>{flag}</code></> }}
      >
        <label htmlFor={id} className={hint ? "has-hint" : undefined}>{optionLabel(t, option.key)}</label>
      </Tooltip>
      <div className="control">
        <Control
          id={id} option={option} value={values[option.key] ?? ""} values={values}
          disabled={inactive} invalid={invalid} onChange={(v) => onChange(option.key, v)}
        />
        {invalid && <div className="error" role="alert">{t.ui.invalid}</div>}
      </div>
    </div>
  );
});

function controlFor(o: Option) {
  if (o.kind === "flag") return FlagControl;
  if (o.kind === "file") return FileControl;
  if (o.kind === "enum" && !o.lookup) return EnumControl;
  if (o.lookup || o.values.length) return SuggestControl;
  return InputControl;
}

function FlagControl({ id, option, value, disabled, onChange }: ControlProps) {
  const on = option.inverted ? !value : !!value;
  return (
    <Switch
      id={id} checked={on} disabled={disabled}
      onChange={(_, d) => onChange(d.checked !== option.inverted ? "true" : "")}
    />
  );
}

function EnumControl({ id, option, value, disabled, onChange }: ControlProps) {
  const t = useMessages();
  // The unset choice stands for scrcpy's default, so do not list that twice.
  const choices = option.values.filter((v) => v !== option.default);
  const selected = value === option.default ? "" : value;
  return (
    <Select id={id} size="small" value={selected} data-unset={selected ? undefined : ""} disabled={disabled} onChange={(_, d) => onChange(d.value)}>
      <option value="">{option.default ? valueLabel(t, option.key, option.default) : t.ui.default}</option>
      {choices.map((v) => <option key={v} value={v}>{valueLabel(t, option.key, v)}</option>)}
    </Select>
  );
}

function InputControl({ id, option, value, disabled, invalid, onChange }: ControlProps) {
  return (
    <Input
      id={id} size="small" value={value} disabled={disabled} placeholder={option.default}
      inputMode={option.kind === "number" ? "numeric" : undefined}
      contentAfter={option.unit ? <span className="unit">{option.unit}</span> : undefined}
      aria-invalid={invalid} onChange={(_, d) => onChange(d.value)}
    />
  );
}

function SuggestControl({ id, option, value, values, disabled, invalid, onChange }: ControlProps) {
  const t = useMessages();
  const lookup = useLookup(option.lookup, values, t);
  // Filter only while typing: reopening a filled field should show everything.
  const [typed, setTyped] = useState(false);

  const all: Choice[] = lookup.choices ?? option.values.map((v) => ({ value: v, label: valueLabel(t, option.key, v) }));
  const needle = value.toLowerCase();
  const startsWith = (c: Choice) => c.label.toLowerCase().startsWith(needle);
  const shown = typed && needle
    ? all.filter((c) => `${c.label} ${c.value}`.toLowerCase().includes(needle)).sort((a, b) => Number(startsWith(b)) - Number(startsWith(a)))
    : all;

  const status = lookup.needsDevice && !all.length ? t.ui.selectDevice
    : lookup.loading ? t.ui.loading
    : shown.length ? "" : t.ui.noResults;

  return (
    <Combobox
      id={id} size="small" freeform clearable value={value} selectedOptions={value ? [value] : []} disabled={disabled}
      placeholder={option.default || t.ui.auto} aria-invalid={invalid}
      listbox={{ className: option.lookup ? "wide-list" : undefined }}
      onOpenChange={(_, d) => { if (d.open) lookup.load(); setTyped(false); }}
      onChange={(e) => { setTyped(true); onChange(e.target.value); }}
      onOptionSelect={(e, d) => {
        // Typing also deselects the current option; the text is already handled.
        if (d.optionValue === undefined && e.type === "change") return;
        setTyped(false);
        onChange(d.optionValue ?? "");
      }}
    >
      {shown.slice(0, maxChoices).map((c) => (
        <ComboOption key={c.value} value={c.value} text={c.value}>
          <span className="choice"><span>{c.label}</span>{c.note && <span className="note">{c.note}</span>}</span>
        </ComboOption>
      ))}
      {status && <ComboOption key="status" value="" text="" disabled checkIcon={null}>{status}</ComboOption>}
    </Combobox>
  );
}

function FileControl({ id, value, disabled, onChange }: ControlProps) {
  const t = useMessages();
  const browse = async () => {
    const path = await Panel.ChooseRecording(value);
    if (path) onChange(path);
  };
  return (
    <Input
      id={id} size="small" value={value} disabled={disabled} title={value} onChange={(_, d) => onChange(d.value)}
      contentAfter={<Button appearance="transparent" size="small" icon={<FolderOpen16Regular />} title={t.ui.browse} aria-label={t.ui.browse} onClick={browse} />}
    />
  );
}
