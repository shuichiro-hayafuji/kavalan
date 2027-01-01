import { createRoot } from "react-dom/client";
import { Opening } from "./opening";
import { App } from "./main";
import { OwnerAccess } from "./owner";
import { apiFetch } from "./transport";
import { deviceChat, type Infer } from "./device-chat";

declare const KAVALAN_DEVICE_TRIAL: boolean;
const trial =
  typeof KAVALAN_DEVICE_TRIAL !== "undefined" && KAVALAN_DEVICE_TRIAL;
const simulate: Infer = async ({ Turn }) => {
  if (Turn.Question !== "食費の変更を試算" || Turn.Version !== "trial")
    return { Failure: "unavailable" };
  if (!Turn.History?.length)
    return {
      Output: JSON.stringify({
        Preview: {
          Version: Turn.Version,
          Changes: [{ ID: "food", Limit: 400 }],
        },
      }),
    };
  if (
    Turn.History.length !== 1 ||
    !Turn.History[0].Result.includes("Differences")
  )
    return { Failure: "unavailable" };
  return { Output: JSON.stringify({ Answer: "食費の試算を確認しました" }) };
};

function mock(label: string, account: string) {
  return {
    label,
    async credential(nonce: string) {
      const r = await apiFetch("/v1/mock-account", {
        method: "POST",
        body: JSON.stringify({ nonce, account }),
      });
      if (!r.ok) throw new Error();
      return r.text();
    },
  };
}

createRoot(document.getElementById("root")!).render(
  <OwnerAccess
    description="認証テスト用の架空データです。Googleには接続しません。"
    providers={[
      mock("本人として試す", "owner"),
      mock("別のアカウントで試す", "other"),
    ]}
  >
    {KAVALAN_DEMO ? (
      <App />
    ) : (
      <Opening owner>
        <App
          owner
          trialChat={
            trial
              ? (requestID, signal, send) =>
                  deviceChat(simulate, requestID, signal, send)
              : undefined
          }
        />
      </Opening>
    )}
  </OwnerAccess>,
);
