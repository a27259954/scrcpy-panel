import { Button } from "@fluentui/react-components";
import { Copy16Regular } from "@fluentui/react-icons";
import { copy } from "../api";
import { useMessages } from "../i18n";

const installCommand = navigator.userAgent.includes("Windows") ? "winget install --id Genymobile.scrcpy -e"
  : navigator.userAgent.includes("Mac") ? "brew install scrcpy" : "sudo apt install scrcpy";

interface Props { onDetect: () => void; onChoose: () => void }

export function MissingScrcpy({ onDetect, onChoose }: Props) {
  const t = useMessages();
  return (
    <main className="missing">
      <h2>{t.ui.noScrcpy}</h2>
      <div className="install">
        <code>{installCommand}</code>
        <Button appearance="subtle" size="small" icon={<Copy16Regular />} title={t.ui.copy} aria-label={t.ui.copy} onClick={() => copy(installCommand)} />
      </div>
      <div>
        <Button appearance="primary" onClick={onDetect}>{t.ui.detect}</Button>{" "}
        <Button onClick={onChoose}>{t.ui.chooseScrcpy}</Button>
      </div>
    </main>
  );
}
