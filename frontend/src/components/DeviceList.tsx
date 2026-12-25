import { Button, Menu, MenuItem, MenuList, MenuPopover, MenuTrigger, Spinner } from "@fluentui/react-components";
import { ArrowClockwise16Regular, MoreHorizontal16Regular, UsbPlug20Regular, Wifi120Regular, WifiSettings20Regular } from "@fluentui/react-icons";
import { useState } from "react";
import { type Device, isReady, Panel } from "../api";
import { type Messages, useMessages } from "../i18n";

interface Props {
  devices: Device[];
  selected: string;
  onSelect: (serial: string) => void;
  onAddWireless: () => void;
  onError: (err: unknown) => void;
}

export function DeviceList({ devices, selected, onSelect, onAddWireless, onError }: Props) {
  const t = useMessages();
  const [busy, setBusy] = useState("");

  const run = async (id: string, action: () => Promise<void>) => {
    setBusy(id);
    try { await action(); } catch (err) { onError(err); } finally { setBusy(""); }
  };

  return (
    <section className="pane">
      <header>
        <h2>{t.ui.devices}</h2>
        <Button appearance="subtle" size="small" icon={<WifiSettings20Regular />} title={t.ui.addWireless} aria-label={t.ui.addWireless} onClick={onAddWireless} />
        <Button
          appearance="subtle" size="small" icon={busy === "adb" ? <Spinner size="extra-tiny" /> : <ArrowClockwise16Regular />}
          title={t.ui.restartAdb} aria-label={t.ui.restartAdb} disabled={!!busy} onClick={() => run("adb", Panel.RestartADB)}
        />
      </header>
      {!devices.length && <p className="muted">{t.ui.noDevices}</p>}
      <ul>
        {devices.map((d) => (
          <li key={d.serial} className="row" data-selected={d.serial === selected || undefined}>
            <button type="button" className="row-main" aria-pressed={d.serial === selected} disabled={!isReady(d)} onClick={() => onSelect(d.serial)}>
              {d.wireless ? <Wifi120Regular /> : <UsbPlug20Regular />}
              <span className="row-text">
                <span>{d.model || d.serial}</span>
                {isReady(d)
                  ? d.model && <span className="note mono">{d.serial}</span>
                  : <span className="warn">{(t.state as Messages["state"] & Record<string, string>)[d.state] ?? t.state.other}</span>}
              </span>
            </button>
            {busy === d.serial ? <Spinner size="extra-tiny" /> : (isReady(d) || d.wireless) && (
              <Menu>
                <MenuTrigger disableButtonEnhancement>
                  <Button appearance="transparent" size="small" icon={<MoreHorizontal16Regular />} title={t.ui.more} aria-label={t.ui.more} />
                </MenuTrigger>
                <MenuPopover>
                  <MenuList>
                    {d.wireless
                      ? <MenuItem onClick={() => run(d.serial, () => Panel.Disconnect(d.serial))}>{t.ui.disconnect}</MenuItem>
                      : <MenuItem onClick={() => run(d.serial, () => Panel.EnableWireless(d.serial))}>{t.ui.switchWireless}</MenuItem>}
                  </MenuList>
                </MenuPopover>
              </Menu>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
