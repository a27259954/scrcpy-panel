import { Button, Dialog, DialogBody, DialogContent, DialogSurface, DialogTitle, Input, Radio, RadioGroup, Select, Switch } from "@fluentui/react-components";
import { Dismiss20Regular, FolderOpen16Regular } from "@fluentui/react-icons";
import { useState } from "react";
import { type Install, Panel, type Settings, WebcamStatus } from "../api";
import { languages, useMessages } from "../i18n";

interface Props {
  settings: Settings;
  install: Install;
  webcam: WebcamStatus;
  onChange: (change: Partial<Settings>) => void;
  onClose: () => void;
  onInstallWebcam: () => Promise<unknown>;
  onRemoveWebcam: () => Promise<unknown>;
}

export function SettingsDialog({ settings, install, webcam, onChange, onClose, onInstallWebcam, onRemoveWebcam }: Props) {
  const t = useMessages();
  return (
    <Dialog open onOpenChange={onClose}>
      <DialogSurface>
        <DialogBody>
          <DialogTitle action={<Button appearance="subtle" icon={<Dismiss20Regular />} aria-label={t.ui.close} onClick={onClose} />}>{t.ui.settings}</DialogTitle>
          <DialogContent className="settings">
            <label htmlFor="language">{t.ui.language}</label>
            <Select id="language" value={settings.language} onChange={(_, d) => onChange({ language: d.value })}>
              {languages.map((l) => <option key={l.tag} value={l.tag}>{l.name}</option>)}
            </Select>
            <span id="theme">{t.ui.theme}</span>
            <RadioGroup layout="horizontal" aria-labelledby="theme" value={settings.theme} onChange={(_, d) => onChange({ theme: d.value })}>
              <Radio value="light" label={t.ui.light} />
              <Radio value="dark" label={t.ui.dark} />
            </RadioGroup>
            <label htmlFor="scrcpy">{t.ui.scrcpyPath}</label>
            <PathInput id="scrcpy" value={settings.scrcpyPath} detected={install.path} onChange={(scrcpyPath) => onChange({ scrcpyPath })} />
            <label htmlFor="adb">{t.ui.adbPath}</label>
            <PathInput id="adb" value={settings.adbPath} detected={install.adb} onChange={(adbPath) => onChange({ adbPath })} />
            <label htmlFor="stop">{t.ui.stopOnExit}</label>
            <Switch id="stop" checked={settings.stopOnExit} onChange={(_, d) => onChange({ stopOnExit: d.checked })} />
            {webcam !== WebcamStatus.StatusUnsupported && (
              <>
                <span>{t.ui.webcamComponent}</span>
                <WebcamComponent status={webcam} onInstall={onInstallWebcam} onRemove={onRemoveWebcam} />
              </>
            )}
            <span>scrcpy</span>
            <span>{install.version || "–"}</span>
          </DialogContent>
        </DialogBody>
      </DialogSurface>
    </Dialog>
  );
}

interface WebcamProps { status: WebcamStatus; onInstall: () => Promise<unknown>; onRemove: () => Promise<unknown> }

function WebcamComponent({ status, onInstall, onRemove }: WebcamProps) {
  const t = useMessages();
  const [waiting, setWaiting] = useState(false);
  const run = async (change: () => Promise<unknown>) => {
    setWaiting(true);
    await change();
    setWaiting(false);
  };
  const outdated = status === WebcamStatus.StatusOutdated;
  return (
    <span className="component">
      {status === WebcamStatus.StatusReady ? t.ui.installed : outdated ? t.ui.outdated : t.ui.notInstalled}
      {status !== WebcamStatus.StatusReady && <Button size="small" disabled={waiting} onClick={() => run(onInstall)}>{outdated ? t.ui.update : t.ui.install}</Button>}
      {status !== WebcamStatus.StatusMissing && <Button size="small" disabled={waiting} onClick={() => run(onRemove)}>{t.ui.uninstall}</Button>}
    </span>
  );
}

interface PathProps { id: string; value: string; detected: string; onChange: (path: string) => void }

function PathInput({ id, value, detected, onChange }: PathProps) {
  const t = useMessages();
  const [text, setText] = useState(value);
  const commit = (path: string) => {
    setText(path);
    if (path !== value) onChange(path);
  };
  const browse = async () => {
    const path = await Panel.ChooseExecutable();
    if (path) commit(path);
  };
  return (
    <Input
      id={id} value={text} placeholder={detected} title={text || detected} spellCheck={false}
      onChange={(_, d) => setText(d.value)} onBlur={() => commit(text.trim())}
      contentAfter={<Button appearance="transparent" size="small" icon={<FolderOpen16Regular />} title={t.ui.browse} aria-label={t.ui.browse} onClick={browse} />}
    />
  );
}
