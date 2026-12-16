import { useEffect, useState } from "react";
import { sessions, type SessionCard } from "./sessions";

export function RecentConsultations({
  version,
  disabled,
  select,
}: {
  version: string;
  disabled: boolean;
  select: (card: SessionCard) => void;
}) {
  const [open, setOpen] = useState(false);
  const [items, setItems] = useState<SessionCard[]>();
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    sessions(version, controller.signal)
      .then((cards) => {
        if (!controller.signal.aborted) setItems(cards);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [open, version]);
  useEffect(() => {
    if (!items?.length) return;
    const timer = window.setTimeout(
      () =>
        setItems(
          items.filter((card) => Date.parse(card.ExpiresAt) > Date.now()),
        ),
      Math.min(
        86400000,
        Math.max(
          1,
          Math.min(...items.map((card) => Date.parse(card.ExpiresAt))) -
            Date.now(),
        ),
      ),
    );
    return () => window.clearTimeout(timer);
  }, [items]);
  return (
    <div className="resume-list">
      <button
        disabled={disabled}
        aria-expanded={open}
        onClick={() => {
          setItems(undefined);
          setFailed(false);
          setOpen(!open);
        }}
      >
        {open ? "相談一覧を閉じる" : "前の相談を続ける"}
      </button>
      {open &&
        (failed ? (
          <p role="alert">
            相談を取得できませんでした。一覧を開き直してください。
          </p>
        ) : !items ? (
          <p role="status">相談を確認中です。</p>
        ) : !items.length ? (
          <p>この家計で再開できる相談はありません。</p>
        ) : (
          items.map((card) => (
            <button
              key={card.ThreadID}
              disabled={disabled}
              onClick={() => {
                if (
                  card.Version === version &&
                  Date.parse(card.ExpiresAt) > Date.now()
                )
                  select(card);
              }}
            >
              <strong>{card.Title}</strong>
              <small>
                {card.Revision}往復 ·{" "}
                {new Date(card.ExpiresAt).toLocaleString("ja-JP", {
                  month: "numeric",
                  day: "numeric",
                  hour: "2-digit",
                  minute: "2-digit",
                })}
                まで再開できます
              </small>
            </button>
          ))
        ))}
    </div>
  );
}
