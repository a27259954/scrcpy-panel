import { Button, ProgressBar } from "@fluentui/react-components";
import { Copy16Regular } from "@fluentui/react-icons";
import { copy, type Download } from "../api";
import { useMessages } from "../i18n";

const installCommand = navigator.userAgent.includes("Mac") ? "brew install scrcpy" : "sudo apt install scrcpy";
const megabytes = (n: number) => (n / 1e6).toFixed(1);

interface Props {
  download: Download;
  /** The user chose a location, which has no scrcpy. */
  misplaced: boolean;
  onDownload: () => void;
  onDetect: () => void;
  onChoose: () => void;
}

export function MissingScrcpy({ download, misplaced, onDownload, onDetect, onChoose }: Props) {
  const t = useMessages();
  if (download.active) {
    return (
      <main className="missing">
        <h2>{t.ui.downloading}</h2>
        <ProgressBar value={download.total > 0 ? download.done / download.total : undefined} aria-label={t.ui.downloading} />
        <span className="note">{download.total > 0 ? `${megabytes(download.done)} / ${megabytes(download.total)} MB` : "\u00a0"}</span>
      </main>
    );
  }
  const canDownload = download.available && !misplaced;
  return (
    <main className="missing">
      <h2>{canDownload && download.error ? t.ui.downloadFailed : t.ui.noScrcpy}</h2>
      {canDownload && download.error && <p className="error">{download.error}</p>}
      {!download.available && (
        <div className="install">
          <code>{installCommand}</code>
          <Button appearance="subtle" size="small" icon={<Copy16Regular />} title={t.ui.copy} aria-label={t.ui.copy} onClick={() => copy(installCommand)} />
        </div>
      )}
      <div>
        {canDownload
          ? <Button appearance="primary" onClick={onDownload}>{t.ui.retry}</Button>
          : <Button appearance="primary" onClick={onDetect}>{t.ui.detect}</Button>}{" "}
        <Button onClick={onChoose}>{t.ui.chooseScrcpy}</Button>
      </div>
    </main>
  );
}
