import { microsoftReturn } from "./microsoft-return";
import { createRoot } from "react-dom/client";
import { App } from "./main";
import { Opening } from "./opening";
import { OwnerAccess } from "./owner";

document.title = "日々の記録と家計 · KAVALAN";
if (location.pathname === "/microsoft/callback") void microsoftReturn();
else
  createRoot(document.getElementById("root")!).render(
    <OwnerAccess description="本人専用の記録です。AIとの連携と予定の同期は、Googleログインとは別に管理します。">
      <Opening owner>
        <App owner />
      </Opening>
    </OwnerAccess>,
  );
