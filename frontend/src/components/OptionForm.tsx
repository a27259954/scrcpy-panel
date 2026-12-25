import { Button, Input, SearchBox, Tab, TabList } from "@fluentui/react-components";
import { ArrowReset20Regular, ChevronDown16Regular, ChevronRight16Regular } from "@fluentui/react-icons";
import { useCallback, useMemo, useState } from "react";
import { type Config, Mode, type Option, Section } from "../api";
import { type Messages, optionLabel, useMessages, valueLabel } from "../i18n";
import { OptionField } from "./OptionField";

interface Props {
  modes: Mode[];
  sections: Section[];
  options: Option[];
  config: Config;
  inactive: string[];
  problems: string[];
  onMode: (mode: Mode) => void;
  onChange: (change: (c: Config) => Config) => void;
  onReset: () => void;
}

export function OptionForm({ modes, sections, options, config, inactive, problems, onMode, onChange, onReset }: Props) {
  const t = useMessages();
  const [query, setQuery] = useState("");
  // Sections the user toggled away from their initial state, per mode.
  const [toggled, setToggled] = useState<Record<string, boolean>>({});

  const setValue = useCallback((key: string, value: string) => {
    onChange((c) => {
      const values = { ...c.values };
      if (value) values[key] = value;
      else delete values[key];
      return { ...c, values };
    });
  }, [onChange]);

  const needle = query.trim().toLowerCase();
  const groups = useMemo(() => sections
    .map((section) => ({
      section,
      options: options.filter((o) => o.section === section && o.modes.includes(config.mode)
        && (!needle || `${optionLabel(t, o.key)} ${o.key}`.toLowerCase().includes(needle))),
    }))
    .filter((g) => g.options.length), [sections, options, config.mode, needle, t]);

  const changed = config.extra !== "" || Object.keys(config.values).length > 0;

  return (
    <main className="form">
      <header className="form-head">
        <TabList size="small" selectedValue={config.mode} onTabSelect={(_, d) => onMode(d.value as Mode)}>
          {modes.map((m) => <Tab key={m} value={m}>{t.mode[m as keyof Messages["mode"]]}</Tab>)}
        </TabList>
        <span className="spacer" />
        <SearchBox size="small" placeholder={t.ui.search} value={query} onChange={(_, d) => setQuery(d.value)} />
        <Button
          appearance="subtle" size="small" icon={<ArrowReset20Regular />} disabled={!changed}
          title={t.ui.reset} aria-label={t.ui.reset} onClick={onReset}
        />
      </header>
      <div className="sections">
        {!groups.length && <p className="muted">{t.ui.noMatch}</p>}
        {groups.map(({ section, options }, i) => {
          const id = `${config.mode}/${section}`;
          const open = !!needle || (i < 2) !== !!toggled[id];
          return (
            <section key={id}>
              <button
                type="button" className="section-head" aria-expanded={open} disabled={!!needle}
                onClick={() => setToggled((s) => ({ ...s, [id]: !s[id] }))}
              >
                {open ? <ChevronDown16Regular /> : <ChevronRight16Regular />}
                <span>{t.section[section as keyof Messages["section"]]}</span>
                {!open && <span className="summary">{summary(t, options, config)}</span>}
              </button>
              {open && (
                <div className="fields">
                  {options.map((o) => (
                    <OptionField
                      key={o.key} option={o} values={config.values} onChange={setValue}
                      inactive={inactive.includes(o.key)} invalid={problems.includes(o.key)}
                    />
                  ))}
                  {section === Section.SectionConnection && config.mode !== Mode.ModeWebcam && !needle && (
                    <div className="field field-wide">
                      <label htmlFor="extra">{t.ui.extra}</label>
                      <div className="control">
                        <Input
                          id="extra" size="small" className="mono" value={config.extra} spellCheck={false}
                          aria-invalid={problems.includes("extra")}
                          onChange={(_, d) => onChange((c) => ({ ...c, extra: d.value }))}
                        />
                      </div>
                    </div>
                  )}
                </div>
              )}
            </section>
          );
        })}
      </div>
    </main>
  );
}

/** What was changed in a collapsed section. */
function summary(t: Messages, options: Option[], { values, extra }: Config): string {
  const parts = options.filter((o) => values[o.key]).map((o) => {
    const label = optionLabel(t, o.key);
    if (o.kind === "flag") return o.inverted ? `${label}: ${t.ui.off}` : label;
    return `${label}: ${valueLabel(t, o.key, values[o.key])}`;
  });
  if (extra && options[0].section === Section.SectionConnection) parts.push(extra);
  return parts.join("  ·  ");
}
