import { createRoot } from "react-dom/client";
import { App } from "./main";
import { Opening } from "./opening";
import { OwnerAccess } from "./owner";

document.title = "日々の記録と家計 · KAVALAN";
createRoot(document.getElementById("root")!).render(
  <OwnerAccess description="本人専用の記録です。外部AIと予定の同期は未接続です。">
    <Opening owner>
      <App owner />
    </Opening>
  </OwnerAccess>,
);
