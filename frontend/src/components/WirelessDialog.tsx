import { Button, Dialog, DialogBody, DialogContent, DialogSurface, DialogTitle, Field, Input } from "@fluentui/react-components";
import { Dismiss20Regular } from "@fluentui/react-icons";
import { type FormEvent, useState } from "react";
import { describeError, Panel } from "../api";
import { useMessages } from "../i18n";

export function WirelessDialog({ onClose }: { onClose: () => void }) {
  const t = useMessages();
  const [address, setAddress] = useState("");
  const [pairAddress, setPairAddress] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState({ text: "", failed: false });

  const submit = (action: () => Promise<void>, done: () => void) => async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setMessage({ text: "", failed: false });
    try {
      await action();
      done();
    } catch (err) {
      const { title, detail } = describeError(t, err);
      setMessage({ text: detail ? `${title}: ${detail}` : title, failed: true });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open onOpenChange={onClose}>
      <DialogSurface className="dialog-small">
        <DialogBody>
          <DialogTitle action={<Button appearance="subtle" icon={<Dismiss20Regular />} aria-label={t.ui.close} onClick={onClose} />}>{t.ui.addWireless}</DialogTitle>
          <DialogContent>
            <form className="inline-form" onSubmit={submit(() => Panel.Connect(address), onClose)}>
              <Field label={t.ui.address}>
                <Input autoFocus value={address} placeholder="192.168.1.20:5555" onChange={(_, d) => setAddress(d.value)} />
              </Field>
              <Button type="submit" appearance="primary" disabled={busy || !address.trim()}>{t.ui.connect}</Button>
            </form>
            <h3>{t.ui.pairNeeded}</h3>
            <form className="inline-form" onSubmit={submit(() => Panel.Pair(pairAddress, code), () => {
              setAddress(pairAddress.replace(/:\d+$/, ":"));
              setMessage({ text: t.ui.pairDone, failed: false });
            })}>
              <Field label={t.ui.pairAddress}>
                <Input value={pairAddress} placeholder="192.168.1.20:37123" onChange={(_, d) => setPairAddress(d.value)} />
              </Field>
              <Field label={t.ui.pairCode} className="code-field">
                <Input value={code} placeholder="123456" inputMode="numeric" maxLength={6} onChange={(_, d) => setCode(d.value)} />
              </Field>
              <Button type="submit" disabled={busy || !pairAddress.trim() || code.trim().length !== 6}>{t.ui.pair}</Button>
            </form>
            {message.text && <p role="status" className={message.failed ? "error" : undefined}>{message.text}</p>}
          </DialogContent>
        </DialogBody>
      </DialogSurface>
    </Dialog>
  );
}
