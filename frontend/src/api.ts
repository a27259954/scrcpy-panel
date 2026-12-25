// Thin layer over the generated bindings. Go encodes empty slices and maps as
// null in places; everything past this file can rely on them being present.
import { Clipboard } from "@wailsio/runtime";
import type { Device } from "../bindings/scrcpy-panel/internal/adb/models";
import type { Config as RawConfig, Option as RawOption } from "../bindings/scrcpy-panel/internal/options/models";
import { Lookup, Mode, Section } from "../bindings/scrcpy-panel/internal/options/models";
import type { Download } from "../bindings/scrcpy-panel/internal/panel/models";
import * as Panel from "../bindings/scrcpy-panel/internal/panel/panel";
import type { App, Camera, Display, Encoder, Install } from "../bindings/scrcpy-panel/internal/scrcpy/models";
import { State as SessionState, type Session } from "../bindings/scrcpy-panel/internal/session/models";
import type { Settings } from "../bindings/scrcpy-panel/internal/store/models";
import { Status as WebcamStatus } from "../bindings/scrcpy-panel/internal/webcam/models";
import type { Messages } from "./i18n";

export { Lookup, Mode, Panel, Section, SessionState, WebcamStatus };
export type { App, Camera, Device, Display, Download, Encoder, Install, Session, Settings };

export type Values = Record<string, string>;
export interface Config { mode: Mode; values: Values; extra: string }
export interface Preset { id: string; name: string; config: Config }
export interface Option extends Omit<RawOption, "modes" | "values"> { modes: Mode[]; values: string[] }

export const emptyConfig = (mode: Mode): Config => ({ mode, values: {}, extra: "" });

function config(raw: RawConfig): Config {
  return { mode: raw.mode || Mode.ModeScreen, values: { ...raw.values } as Values, extra: raw.extra };
}

export async function load() {
  const s = await Panel.Load();
  return {
    modes: s.modes ?? [],
    sections: s.sections ?? [],
    options: (s.options ?? []).map((o): Option => ({ ...o, modes: o.modes ?? [], values: o.values ?? [] })),
    install: s.install,
    download: s.download,
    webcam: s.webcam,
    devices: s.devices ?? [],
    sessions: s.sessions ?? [],
    settings: s.data.settings,
    /** null on first run */
    presets: s.data.presets?.map((p): Preset => ({ ...p, config: config(p.config) })) ?? null,
    draft: config(s.data.draft),
  };
}

export const isReady = (d: Device) => d.state === "device";

export function sameConfig(a: Config, b: Config): boolean {
  const entries = (c: Config) => JSON.stringify(Object.entries(c.values).filter(([, v]) => v).sort());
  return a.mode === b.mode && a.extra.trim() === b.extra.trim() && entries(a) === entries(b);
}

/** Describes a rejected call in the user's language. */
export function describeError(t: Messages, err: unknown): { title: string; detail: string } {
  const cause = (err as { cause?: { code?: string; detail?: string } })?.cause;
  const known = cause?.code ? (t.error as Record<string, string>)[cause.code] : undefined;
  return known
    ? { title: known, detail: cause?.detail ?? "" }
    : { title: t.error.other, detail: err instanceof Error ? err.message : String(err) };
}

export const copy = (text: string) => Clipboard.SetText(text);
