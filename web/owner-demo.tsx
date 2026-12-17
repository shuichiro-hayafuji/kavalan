import { createRoot } from "react-dom/client";
import { Opening } from "./opening";
import { App } from "./main";
import { OwnerAccess } from "./owner";
import { apiFetch } from "./transport";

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
        <App owner />
      </Opening>
    )}
  </OwnerAccess>,
);
