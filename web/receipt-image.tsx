import { useEffect, useRef, useState } from "react";
import { apiFetch } from "./transport";

export function ReceiptImage({ photo, alt }: { photo: string; alt: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [src, setSrc] = useState("");
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const parent = ref.current?.closest("details");
    let controller: AbortController | undefined;
    let url = "";
    function clear() {
      controller?.abort();
      if (url) URL.revokeObjectURL(url);
      url = "";
    }
    async function load() {
      clear();
      setSrc("");
      setFailed(false);
      if (parent && !parent.open) return;
      controller = new AbortController();
      const { signal } = controller;
      try {
        const r = await apiFetch("/v1/day?photo=" + encodeURIComponent(photo), {
          signal,
        });
        if (!r.ok) throw new Error();
        const blob = await r.blob();
        if (!signal.aborted) {
          url = URL.createObjectURL(blob);
          setSrc(url);
        }
      } catch {
        if (!signal.aborted) setFailed(true);
      }
    }
    parent?.addEventListener("toggle", load);
    void load();
    return () => {
      parent?.removeEventListener("toggle", load);
      clear();
    };
  }, [photo]);
  return (
    <span ref={ref}>
      {failed ? "写真を開けませんでした。" : src && <img src={src} alt={alt} />}
    </span>
  );
}
