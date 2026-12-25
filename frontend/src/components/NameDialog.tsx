import { Button, Dialog, DialogActions, DialogBody, DialogContent, DialogSurface, DialogTitle, Input } from "@fluentui/react-components";
import { useState } from "react";
import { useMessages } from "../i18n";

interface Props { title: string; initial: string; onSave: (name: string) => void; onClose: () => void }

export function NameDialog({ title, initial, onSave, onClose }: Props) {
  const t = useMessages();
  const [name, setName] = useState(initial);
  return (
    <Dialog open onOpenChange={onClose}>
      <DialogSurface className="dialog-small">
        <form onSubmit={(e) => { e.preventDefault(); onSave(name.trim()); }}>
          <DialogBody>
            <DialogTitle>{title}</DialogTitle>
            <DialogContent>
              <Input autoFocus className="fill" value={name} aria-label={t.ui.name} placeholder={t.ui.name} maxLength={60} onChange={(_, d) => setName(d.value)} />
            </DialogContent>
            <DialogActions>
              <Button onClick={onClose}>{t.ui.cancel}</Button>
              <Button type="submit" appearance="primary" disabled={!name.trim()}>{t.ui.save}</Button>
            </DialogActions>
          </DialogBody>
        </form>
      </DialogSurface>
    </Dialog>
  );
}
