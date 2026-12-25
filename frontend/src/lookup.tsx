// Values that have to be read from the device. Each list is fetched the first
// time a control needs it and kept until the device changes.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { type App, type Camera, type Display, type Encoder, Lookup, Panel, type Values } from "./api";
import { type Messages, valueLabel } from "./i18n";

export interface Choice { value: string; label: string; note?: string }

interface Lists {
  cameras?: Camera[];
  apps?: App[];
  displays?: Display[];
  encoders?: { video: Encoder[]; audio: Encoder[] };
}
type ListName = keyof Lists;

const listOf: Record<Exclude<Lookup, Lookup.$zero>, ListName> = {
  [Lookup.LookupCameras]: "cameras",
  [Lookup.LookupCameraSizes]: "cameras",
  [Lookup.LookupCameraFPS]: "cameras",
  [Lookup.LookupApps]: "apps",
  [Lookup.LookupDisplays]: "displays",
  [Lookup.LookupVideoEncoders]: "encoders",
  [Lookup.LookupAudioEncoders]: "encoders",
};

const fetchers: { [K in ListName]: (serial: string) => Promise<Lists[K]> } = {
  cameras: async (s) => (await Panel.Cameras(s)) ?? [],
  apps: async (s) => (await Panel.Apps(s)) ?? [],
  displays: async (s) => (await Panel.Displays(s)) ?? [],
  encoders: async (s) => {
    const e = await Panel.Encoders(s);
    return { video: e.video ?? [], audio: e.audio ?? [] };
  },
};

interface LookupState {
  serial: string;
  lists: Lists;
  loading: Partial<Record<ListName, boolean>>;
  load: (lookup: Lookup) => void;
}

const Context = createContext<LookupState>({ serial: "", lists: {}, loading: {}, load: () => {} });

interface ProviderProps { serial: string; onError: (err: unknown) => void; children: ReactNode }

export function LookupProvider({ serial, onError, children }: ProviderProps) {
  const [lists, setLists] = useState<Lists>({});
  const [loading, setLoading] = useState<LookupState["loading"]>({});
  const current = useRef(serial);
  const requested = useRef(new Set<ListName>());

  useEffect(() => {
    current.current = serial;
    requested.current.clear();
    setLists({});
    setLoading({});
  }, [serial]);

  const load = useCallback(async (lookup: Lookup) => {
    if (!serial || lookup === Lookup.$zero) return;
    const name = listOf[lookup];
    if (requested.current.has(name)) return;
    requested.current.add(name);
    setLoading((l) => ({ ...l, [name]: true }));
    try {
      const list = await fetchers[name](serial);
      if (current.current === serial) setLists((l) => ({ ...l, [name]: list }));
    } catch (err) {
      if (current.current === serial) {
        requested.current.delete(name); // allow another attempt
        onError(err);
      }
    } finally {
      if (current.current === serial) setLoading((l) => ({ ...l, [name]: false }));
    }
  }, [serial, onError]);

  const value = useMemo(() => ({ serial, lists, loading, load }), [serial, lists, loading, load]);
  return <Context.Provider value={value}>{children}</Context.Provider>;
}

/** The camera scrcpy would use for the given options. */
function selectedCamera(cameras: Camera[], values: Values): Camera | undefined {
  if (values["camera-id"]) return cameras.find((c) => c.id === values["camera-id"]);
  if (values["camera-facing"]) return cameras.find((c) => c.facing === values["camera-facing"]);
  return cameras[0];
}

const plain = (values: (string | number)[]): Choice[] => values.map((v) => ({ value: String(v), label: String(v) }));

function encoderChoices(encoders: Encoder[] | undefined, codec: string): Choice[] | undefined {
  return encoders?.filter((e) => e.codec === codec).map((e) => ({ value: e.name, label: e.name, note: e.hardware ? "HW" : "SW" }));
}

export function useLookup(lookup: Lookup, values: Values, t: Messages) {
  const { serial, lists, loading, load } = useContext(Context);
  if (lookup === Lookup.$zero) return { needsDevice: false, loading: false, load: () => {}, choices: undefined };

  const camera = lists.cameras && selectedCamera(lists.cameras, values);
  const choices = ((): Choice[] | undefined => {
    switch (lookup) {
      case Lookup.LookupCameras:
        return lists.cameras?.map((c) => ({
          value: c.id,
          label: `${c.id}  ${valueLabel(t, "camera-facing", c.facing)}`,
          note: c.maxZoom ? `${c.size}  ${c.minZoom}–${c.maxZoom}×` : c.size,
        }));
      case Lookup.LookupCameraSizes:
        if (values["camera-high-speed"]) return camera && plain((camera.highSpeed ?? []).map((s) => s.size));
        return camera && plain(camera.sizes ?? []);
      case Lookup.LookupCameraFPS: {
        if (!values["camera-high-speed"]) return camera && plain(camera.fps ?? []);
        const speeds = camera?.highSpeed ?? [];
        const match = speeds.find((s) => s.size === values["camera-size"]);
        return camera && plain(match?.fps ?? [...new Set(speeds.flatMap((s) => s.fps ?? []))].sort((a, b) => a - b));
      }
      case Lookup.LookupApps:
        return lists.apps && [...lists.apps]
          .sort((a, b) => Number(a.system) - Number(b.system) || a.name.localeCompare(b.name))
          .map((a) => ({ value: a.package, label: a.name, note: a.package }));
      case Lookup.LookupDisplays:
        return lists.displays?.map((d) => ({ value: d.id, label: d.id, note: d.info }));
      case Lookup.LookupVideoEncoders:
        return encoderChoices(lists.encoders?.video, values["video-codec"] || "h264");
      case Lookup.LookupAudioEncoders:
        return encoderChoices(lists.encoders?.audio, values["audio-codec"] || "opus");
    }
  })();
  return { needsDevice: !serial, loading: !!loading[listOf[lookup]], load: () => load(lookup), choices };
}
