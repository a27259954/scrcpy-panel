import { Button, Menu, MenuItem, MenuList, MenuPopover, MenuTrigger } from "@fluentui/react-components";
import { Add20Regular, MoreHorizontal16Regular, Play16Regular } from "@fluentui/react-icons";
import { useState } from "react";
import { type Config, type Preset, sameConfig } from "../api";
import { type Messages, useMessages } from "../i18n";
import { NameDialog } from "./NameDialog";

interface Props {
  presets: Preset[];
  config: Config;
  canStart: (c: Config) => boolean;
  onChange: (presets: Preset[]) => void;
  onApply: (config: Config) => void;
  onStart: (preset: Preset) => void;
}

export function PresetList({ presets, config, canStart, onChange, onApply, onStart }: Props) {
  const t = useMessages();
  const [naming, setNaming] = useState<Preset | "new" | null>(null);
  const replace = (id: string, change: Partial<Preset>) => onChange(presets.map((p) => (p.id === id ? { ...p, ...change } : p)));

  const saveName = (name: string) => {
    if (naming === "new") onChange([...presets, { id: crypto.randomUUID(), name, config }]);
    else if (naming) replace(naming.id, { name });
    setNaming(null);
  };

  return (
    <section className="pane pane-grow">
      <header>
        <h2>{t.ui.presets}</h2>
        <Button appearance="subtle" size="small" icon={<Add20Regular />} title={t.ui.savePreset} aria-label={t.ui.savePreset} onClick={() => setNaming("new")} />
      </header>
      {!presets.length && <p className="muted">{t.ui.noPresets}</p>}
      <ul>
        {presets.map((p) => {
          const current = sameConfig(p.config, config);
          const mode = t.mode[p.config.mode as keyof Messages["mode"]];
          return (
            <li key={p.id} className="row" data-selected={current || undefined}>
              <button type="button" className="row-main" aria-pressed={current} onClick={() => onApply(p.config)}>
                <span className="row-text">
                  <span>{p.name}</span>
                  {!p.name.includes(mode) && <span className="note">{mode}</span>}
                </span>
              </button>
              <Button
                appearance="transparent" size="small" icon={<Play16Regular />} title={t.ui.start} aria-label={`${t.ui.start}: ${p.name}`}
                disabled={!canStart(p.config)} onClick={() => onStart(p)}
              />
              <Menu>
                <MenuTrigger disableButtonEnhancement>
                  <Button appearance="transparent" size="small" icon={<MoreHorizontal16Regular />} title={t.ui.more} aria-label={t.ui.more} />
                </MenuTrigger>
                <MenuPopover>
                  <MenuList>
                    <MenuItem onClick={() => setNaming(p)}>{t.ui.rename}</MenuItem>
                    <MenuItem disabled={current} onClick={() => replace(p.id, { config })}>{t.ui.overwrite}</MenuItem>
                    <MenuItem onClick={() => onChange(presets.filter((x) => x.id !== p.id))}>{t.ui.delete}</MenuItem>
                  </MenuList>
                </MenuPopover>
              </Menu>
            </li>
          );
        })}
      </ul>
      {naming && (
        <NameDialog
          title={naming === "new" ? t.ui.savePreset : t.ui.rename} initial={naming === "new" ? "" : naming.name}
          onSave={saveName} onClose={() => setNaming(null)}
        />
      )}
    </section>
  );
}
