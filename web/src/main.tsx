import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { createHttpApi } from "./api/http";
import { browserTabs } from "./api/share";
import "./styles.css";

// The service worker makes the UI an installable app that gets Push
// Notifications and shows an offline page; it caches no data.
if ("serviceWorker" in navigator) void navigator.serviceWorker.register("/sw.js");

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App api={createHttpApi({ tabs: browserTabs() })} />
  </StrictMode>,
);
