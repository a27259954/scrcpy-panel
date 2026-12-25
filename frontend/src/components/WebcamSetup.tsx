import { Button, Dialog, DialogActions, DialogBody, DialogContent, DialogSurface, DialogTitle } from "@fluentui/react-components";
import { useState } from "react";
import { useMessages } from "../i18n";

interface Props {
  /** Resolves once the user answered Windows. */
  onContinue: () => Promise<void>;
  onClose: () => void;
}

/** Announces the administrator prompt, which would be alarming by surprise. */
export function WebcamSetup({ onContinue, onClose }: Props) {
  const t = useMessages();
  const [waiting, setWaiting] = useState(false);
  const proceed = async () => {
    setWaiting(true);
    await onContinue();
    onClose();
  };
  return (
    <Dialog open onOpenChange={() => !waiting && onClose()}>
      <DialogSurface className="dialog-small">
        <DialogBody>
          <DialogTitle>{t.ui.webcamSetup}</DialogTitle>
          <DialogContent>{t.ui.webcamSetupText}</DialogContent>
          <DialogActions>
            <Button disabled={waiting} onClick={onClose}>{t.ui.cancel}</Button>
            <Button appearance="primary" disabled={waiting} onClick={proceed}>{t.ui.continue}</Button>
          </DialogActions>
        </DialogBody>
      </DialogSurface>
    </Dialog>
  );
}
