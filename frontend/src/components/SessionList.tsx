import { Button, Tooltip } from "@fluentui/react-components";
import { Dismiss16Regular, Stop16Regular } from "@fluentui/react-icons";
import { Events } from "@wailsio/runtime";
import { useEffect, useRef, useState } from "react";
import { copy, type Device, Mode, Panel, type Session, SessionState } from "../api";
import { type Messages, useMessages } from "../i18n";

interface Props { sessions: Session[]; devices: Device[] }

export function SessionList({ sessions, devices }: Props) {
  const t = useMessages();
  const [openLog, setOpenLog] = useState("");
  if (!sessions.length) return null;

  return (
    <ul className="sessions">
      {[...sessions].reverse().map((s) => {
        const exited = s.state === SessionState.StateExited;
        const failed = exited && !!s.issue;
        const status = !exited ? t.ui[s.state as "running" | "stopping"] : failed ? t.ui.failed : t.ui.exited;
        return (
          <li key={s.id}>
            <div className="session">
              <span className="status" data-status={failed ? "failed" : s.state}>{status}</span>
              <span className="session-name">{s.name || t.mode[s.mode as keyof Messages["mode"]]}</span>
              <span className="note">{devices.find((d) => d.serial === s.serial)?.model || s.serial}</span>
              <span className={failed ? "session-issue error" : s.issue ? "session-issue warn" : "session-issue note"}>
                {s.issue ? t.issue[s.issue as keyof Messages["issue"]] : s.mode === Mode.ModeWebcam && s.state === SessionState.StateRunning && (
                  <Tooltip relationship="description" content={t.ui.webcamSharing}><span className="has-hint">{t.ui.webcamInUse}</span></Tooltip>
                )}
              </span>
              <Button appearance="subtle" size="small" aria-expanded={openLog === s.id} onClick={() => setOpenLog(openLog === s.id ? "" : s.id)}>{t.ui.log}</Button>
              {exited
                ? <Button appearance="subtle" size="small" icon={<Dismiss16Regular />} title={t.ui.remove} aria-label={t.ui.remove} onClick={() => Panel.Remove(s.id)} />
                : <Button size="small" icon={<Stop16Regular />} disabled={s.state === SessionState.StateStopping} onClick={() => Panel.Stop(s.id)}>{t.ui.stop}</Button>}
            </div>
            {openLog === s.id && <Log id={s.id} />}
          </li>
        );
      })}
    </ul>
  );
}

const maxLines = 1000;

function Log({ id }: { id: string }) {
  const t = useMessages();
  const [lines, setLines] = useState<string[]>([]);
  const box = useRef<HTMLPreElement>(null);
  const atEnd = useRef(true);

  useEffect(() => {
    let live = true;
    // Read everything on each change of the log rather than merging streams.
    const refresh = async () => {
      const all = await Panel.Log(id);
      if (live) setLines((all ?? []).slice(-maxLines));
    };
    let pending = 0;
    refresh();
    const off = Events.On("log", (e) => {
      if (e.data.id !== id || pending) return;
      pending = window.setTimeout(() => { pending = 0; refresh(); }, 100);
    });
    return () => { live = false; window.clearTimeout(pending); off(); };
  }, [id]);

  useEffect(() => {
    if (atEnd.current && box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [lines]);

  return (
    <div className="log">
      <pre
        ref={box} tabIndex={0}
        onScroll={(e) => { const b = e.currentTarget; atEnd.current = b.scrollHeight - b.scrollTop - b.clientHeight < 8; }}
      >{lines.join("\n")}</pre>
      <Button size="small" appearance="subtle" onClick={() => copy(lines.join("\n"))}>{t.ui.copy}</Button>
    </div>
  );
}
