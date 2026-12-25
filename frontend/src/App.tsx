import {
  Button, createDarkTheme, createLightTheme, FluentProvider, type BrandVariants, type Theme, Toast, ToastBody, Toaster, ToastTitle, useId, useToastController,
} from "@fluentui/react-components";
import { Settings20Regular } from "@fluentui/react-icons";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { type Config, describeError, emptyConfig, isReady, Mode, Panel, type Preset, sameConfig, WebcamStatus } from "./api";
import { CommandBar } from "./components/CommandBar";
import { DeviceList } from "./components/DeviceList";
import { MissingScrcpy } from "./components/MissingScrcpy";
import { OptionForm } from "./components/OptionForm";
import { PresetList } from "./components/PresetList";
import { SessionList } from "./components/SessionList";
import { SettingsDialog } from "./components/SettingsDialog";
import { WebcamSetup } from "./components/WebcamSetup";
import { WirelessDialog } from "./components/WirelessDialog";
import { type Messages, messagesFor, MessagesProvider, systemLanguage } from "./i18n";
import { LookupProvider } from "./lookup";
import { usePanel } from "./usePanel";

const brand: BrandVariants = {
  10: "#04080c", 20: "#0d1b26", 30: "#102d42", 40: "#123b58", 50: "#144a6f", 60: "#165987", 70: "#19699f", 80: "#1f78b4",
  90: "#3a88c0", 100: "#5297cb", 110: "#69a6d5", 120: "#80b5de", 130: "#97c4e7", 140: "#aed3ef", 150: "#c6e2f6", 160: "#dff0fb",
};

const cjkFonts: Record<string, string> = {
  "zh-TW": "'Microsoft JhengHei UI', 'PingFang TC'", "zh-CN": "'Microsoft YaHei UI', 'PingFang SC'",
  ja: "'Yu Gothic UI', 'Hiragino Sans'", ko: "'Malgun Gothic', 'Apple SD Gothic Neo'",
};

function themeFor(name: string, language: string): Theme {
  const base = name === "dark" ? createDarkTheme(brand) : createLightTheme(brand);
  const fonts = ["'Segoe UI'", cjkFonts[language], "system-ui", "sans-serif"].filter(Boolean).join(", ");
  return { ...base, fontFamilyBase: fonts, borderRadiusMedium: "3px", borderRadiusLarge: "4px", borderRadiusXLarge: "4px" };
}

export default function App() {
  const toaster = useId("toaster");
  const { dispatchToast } = useToastController(toaster);
  const messages = useRef<Messages>(messagesFor(systemLanguage()));
  const [dialog, setDialog] = useState<"" | "settings" | "wireless">("");
  // What to start once the webcam is set up.
  const [pending, setPending] = useState<{ config: Config; name: string } | null>(null);

  const onError = useCallback((err: unknown) => {
    const { title, detail } = describeError(messages.current, err);
    dispatchToast(<Toast><ToastTitle>{title}</ToastTitle>{detail && <ToastBody>{detail}</ToastBody>}</Toast>, { intent: "error" });
  }, [dispatchToast]);

  const panel = usePanel(onError);
  const { state, serial, preview } = panel;
  const { language, theme } = state?.settings ?? { language: systemLanguage(), theme: "light" };
  const t = messagesFor(language);
  messages.current = t;
  const fluentTheme = useMemo(() => themeFor(theme, language), [theme, language]);

  useEffect(() => {
    document.documentElement.lang = language;
    document.documentElement.style.colorScheme = theme;
  }, [language, theme]);

  // Keyboard-only mode works without adb, hence without a listed device.
  const canStart = useCallback((c: Config) => !!serial || c.mode === Mode.ModeOTG, [serial]);

  if (!state) return <FluentProvider theme={fluentTheme}><div className="app" /><Toaster toasterId={toaster} /></FluentProvider>;

  const launch = async (config: Config, name: string) => {
    try { await Panel.Start(serial, name, config); } catch (err) { onError(err); }
  };
  const start = (config: Config, name = "") => {
    if (config.mode === Mode.ModeWebcam && state.webcam !== WebcamStatus.StatusReady) setPending({ config, name });
    else launch(config, name);
  };
  const startPreset = (p: Preset) => {
    panel.setDraft(p.config);
    start(p.config, p.name);
  };
  const { draft, install, settings } = state;
  // Hide what the installed scrcpy does not know, unless its help was unreadable.
  const options = state.options.filter((o) => !install.flags?.length || install.flags.includes(o.key) || o.key === "vd-size" || o.key === "vd-dpi");
  const blocked = !canStart(draft) ? t.ui.selectDevice : preview.problems.length ? t.ui.invalid : "";

  return (
    // No class name here: Fluent copies it to the containers of its popups.
    <FluentProvider theme={fluentTheme}>
      <MessagesProvider value={t}>
        <LookupProvider serial={state.devices.some((d) => d.serial === serial && isReady(d)) ? serial : ""} onError={onError}>
          <div className="app">
          <aside>
            <DeviceList devices={state.devices} selected={serial} onSelect={panel.setSerial} onAddWireless={() => setDialog("wireless")} onError={onError} />
            <PresetList presets={state.presets} config={draft} canStart={canStart} onChange={panel.savePresets} onApply={panel.setDraft} onStart={startPreset} />
            <Button className="settings-button" appearance="subtle" icon={<Settings20Regular />} onClick={() => setDialog("settings")}>{t.ui.settings}</Button>
          </aside>
          <div className="content">
            {install.path ? (
              <>
                <OptionForm
                  modes={state.modes} sections={state.sections} options={options} config={draft}
                  inactive={preview.inactive} problems={preview.problems}
                  onMode={panel.setMode} onChange={panel.changeDraft} onReset={() => panel.setDraft(emptyConfig(draft.mode))}
                />
                <SessionList sessions={state.sessions} devices={state.devices} />
                <CommandBar command={preview.command} blocked={blocked} onStart={() => start(draft, state.presets.find((p) => sameConfig(p.config, draft))?.name)} />
              </>
            ) : (
              <MissingScrcpy
                download={state.download} misplaced={!!settings.scrcpyPath}
                onDownload={() => Panel.DownloadScrcpy().catch(onError)} onDetect={panel.detect} onChoose={() => setDialog("settings")}
              />
            )}
          </div>
          </div>
          {dialog === "wireless" && <WirelessDialog onClose={() => setDialog("")} />}
          {dialog === "settings" && (
            <SettingsDialog
              settings={settings} install={install} webcam={state.webcam} onClose={() => setDialog("")}
              onChange={(c) => panel.saveSettings({ ...settings, ...c })} onInstallWebcam={panel.installWebcam} onRemoveWebcam={panel.removeWebcam}
            />
          )}
          {pending && (
            <WebcamSetup
              onClose={() => setPending(null)}
              onContinue={async () => { if (await panel.installWebcam()) await launch(pending.config, pending.name); }}
            />
          )}
          <Toaster toasterId={toaster} position="top-end" />
        </LookupProvider>
      </MessagesProvider>
    </FluentProvider>
  );
}
