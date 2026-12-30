import { useState } from "react";
import { ArrowUpRight, FileUp, Link2, Plus, Library } from "lucide-react";
import { Link } from "react-router-dom";
import { ErrorMessage } from "../../components/Feedback";
import { TorrentImportForm } from "./TorrentImportForm";
import { useMagnetImport } from "./useResourceImport";
function MagnetField({
  value,
  change,
  pending,
  invalid,
}: {
  value: string;
  change: (v: string) => void;
  pending: boolean;
  invalid: boolean;
}) {
  return (
    <div className="magnet-field">
      <Link2 className="field-icon" size={22} />
      <input
        id="magnet"
        type="text"
        value={value}
        onChange={(e) => change(e.target.value)}
        placeholder="粘贴 magnet:?xt=urn:btih:…"
        spellCheck={false}
        autoComplete="off"
        maxLength={16384}
        aria-invalid={invalid}
        aria-describedby="magnet-hint"
      />
      <button className="primary-button" disabled={pending || !value.trim()}>
        <Plus size={18} />
        {pending ? "正在解析…" : "解析链接"}
      </button>
    </div>
  );
}
/** Validates a magnet before creating a durable server-side task. */
export function AddMagnetForm() {
  const [source, setSource] = useState<"magnet" | "torrent">("magnet");
  return (
    <section className="add-panel" aria-labelledby="add-heading">
      <AddHeading />
      <div className="resource-source" aria-label="资源来源">
        <button
          type="button"
          aria-pressed={source === "magnet"}
          onClick={() => setSource("magnet")}
        >
          <Link2 size={16} />
          磁力链接
        </button>
        <button
          type="button"
          aria-pressed={source === "torrent"}
          onClick={() => setSource("torrent")}
        >
          <FileUp size={16} />
          种子文件
        </button>
        <Link className="text-button library-link" to="/library">
          <Library size={16} />
          视频库
        </Link>
      </div>
      {source === "torrent" ? <TorrentImportForm /> : <MagnetForm />}
    </section>
  );
}

function MagnetForm() {
  const { raw, setRaw, validation, setValidation, mutation, submit } =
    useMagnetImport();
  return (
    <form onSubmit={submit}>
      <label className="sr-only" htmlFor="magnet">
        磁力链接
      </label>
      <MagnetField
        value={raw}
        change={(value) => {
          setRaw(value);
          setValidation("");
        }}
        pending={mutation.isPending}
        invalid={!!validation}
      />
      <p className="input-hint" id="magnet-hint">
        获取目录后，在文件旁选择播放或下载。
      </p>
      {validation && (
        <p role="alert" className="field-error">
          {validation}
        </p>
      )}
      <ErrorMessage error={mutation.error} />
    </form>
  );
}

function AddHeading() {
  return (
    <div className="add-heading">
      <span className="overline" id="add-heading">
        <Link2 size={15} />
        从一个链接或种子开始
      </span>
      <span className="quiet-label">
        MAGNET URI
        <ArrowUpRight size={13} />
      </span>
    </div>
  );
}
