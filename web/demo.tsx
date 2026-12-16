import { createRoot } from "react-dom/client";
import { App } from "./main";
import { Opening } from "./opening";

createRoot(document.getElementById("root")!).render(
  <Opening>
    <App />
  </Opening>,
);
