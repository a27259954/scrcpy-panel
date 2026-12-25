import { Button } from "@fluentui/react-components";
import { Checkmark16Regular, Copy16Regular, Play16Filled } from "@fluentui/react-icons";
import { useState } from "react";
import { copy } from "../api";
import { useMessages } from "../i18n";

interface Props { command: string; blocked: string; onStart: () => void }

export function CommandBar({ command, blocked, onStart }: Props) {
  const t = useMessages();
  const [copied, setCopied] = useState(false);
  const onCopy = async () => {
    await copy(command);
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1500);
  };
  return (
    <footer className="command-bar">
      <code title={command}>{command}</code>
      <Button
        appearance="subtle" size="small" icon={copied ? <Checkmark16Regular /> : <Copy16Regular />}
        title={copied ? t.ui.copied : t.ui.copy} aria-label={t.ui.copy} onClick={onCopy}
      />
      {blocked && <span className="muted">{blocked}</span>}
      <Button appearance="primary" icon={<Play16Filled />} disabled={!!blocked} onClick={onStart}>{t.ui.start}</Button>
    </footer>
  );
}
