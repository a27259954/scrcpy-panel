import { Events } from "@wailsio/runtime";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { type Config, emptyConfig, isReady, load, Mode, Panel, type Preset, type Settings, WebcamStatus } from "./api";
import { messagesFor, systemLanguage } from "./i18n";

type Loaded = Awaited<ReturnType<typeof load>>;
interface PanelState extends Omit<Loaded, "presets"> { presets: Preset[] }

/** Presets offered on first run. */
function seedPresets(language: string, modes: Mode[]): Preset[] {
  const { seed } = messagesFor(language);
  const preset = (name: string, mode: Mode, values: Config["values"]): Preset =>
    ({ id: crypto.randomUUID(), name, config: { mode, values, extra: "" } });
  return [
    preset(seed.webcam, Mode.ModeWebcam, { "camera-facing": "back", "camera-size": "1920x1080", "video-bit-rate": "16M" }),
    preset(seed.camera, Mode.ModeCamera, {
      "camera-facing": "back", "camera-size": "1920x1080", "video-bit-rate": "30M", "no-audio": "true", "window-title": "PhoneCam",
    }),
    preset(seed.screen, Mode.ModeScreen, {}),
    preset(seed.screenOff, Mode.ModeScreen, { "turn-screen-off": "true", "stay-awake": "true" }),
  ].filter((p) => modes.includes(p.config.mode));
}

/** All application state, kept in step with the Go side. */
export function usePanel(onError: (err: unknown) => void) {
  const [state, setState] = useState<PanelState | null>(null);
  const [serial, setSerial] = useState("");
  const [preview, setPreview] = useState({ command: "", problems: [] as string[], inactive: [] as string[] });
  // Each mode keeps its own options, so that switching modes loses nothing.
  const drafts = useRef<Partial<Record<Mode, Config>>>({});

  const patch = useCallback((p: Partial<PanelState>) => setState((s) => s && { ...s, ...p }), []);

  useEffect(() => {
    let live = true;
    load().then((s) => {
      if (!live) return;
      const dark = window.matchMedia("(prefers-color-scheme: dark)").matches;
      const settings = {
        ...s.settings,
        language: s.settings.language || systemLanguage(),
        theme: s.settings.theme || (dark ? "dark" : "light"),
      };
      const presets = s.presets ?? seedPresets(settings.language, s.modes);
      if (!s.presets) {
        Panel.SaveSettings(settings).catch(onError);
        Panel.SavePresets(presets).catch(onError);
      }
      setState({ ...s, settings, presets });
    }).catch(onError);
    const offs = [
      Events.On("devices", (e) => patch({ devices: e.data ?? [] })),
      Events.On("sessions", (e) => patch({ sessions: e.data ?? [] })),
      Events.On("install", (e) => patch({ install: e.data })),
      Events.On("download", (e) => patch({ download: e.data })),
    ];
    return () => { live = false; offs.forEach((off) => off()); };
  }, [patch, onError]);

  // Keep a ready device selected.
  const devices = state?.devices;
  useEffect(() => {
    if (!devices) return;
    setSerial((s) => (devices.some((d) => d.serial === s && isReady(d)) ? s : (devices.find(isReady)?.serial ?? "")));
  }, [devices]);

  const draft = state?.draft;
  useEffect(() => {
    if (!draft) return;
    let live = true;
    drafts.current[draft.mode] = draft;
    const show = window.setTimeout(() => {
      Panel.Preview(serial, draft).then((p) => live && setPreview({
        command: p.command, problems: (p.problems ?? []).map((x) => x.key), inactive: p.inactive ?? [],
      })).catch(onError);
    }, 50);
    const save = window.setTimeout(() => Panel.SaveDraft(draft).catch(onError), 500);
    return () => { live = false; window.clearTimeout(show); window.clearTimeout(save); };
  }, [draft, serial, onError]);

  const actions = useMemo(() => ({
    setDraft: (draft: Config) => patch({ draft }),
    changeDraft: (change: (c: Config) => Config) => setState((s) => s && { ...s, draft: change(s.draft) }),
    setMode: (mode: Mode) => patch({ draft: drafts.current[mode] ?? emptyConfig(mode) }),
    savePresets: (presets: Preset[]) => {
      patch({ presets });
      Panel.SavePresets(presets).catch(onError);
    },
    saveSettings: async (settings: Settings) => {
      patch({ settings });
      try { patch({ install: await Panel.SaveSettings(settings) }); } catch (err) { onError(err); }
    },
    /** Resolves to whether the webcam can be used now. */
    installWebcam: async () => {
      try {
        const webcam = await Panel.InstallWebcam();
        patch({ webcam });
        return webcam === WebcamStatus.StatusReady;
      } catch (err) { onError(err); return false; }
    },
    removeWebcam: async () => {
      try { patch({ webcam: await Panel.RemoveWebcam() }); } catch (err) { onError(err); }
    },
    detect: async () => {
      try { patch({ install: await Panel.Detect() }); } catch (err) { onError(err); }
    },
  }), [patch, onError]);

  return { state, serial, setSerial, preview, ...actions };
}
