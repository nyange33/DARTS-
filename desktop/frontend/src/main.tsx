import React from "react";
import { createRoot } from "react-dom/client";
import "./style.css";
import { installBrowserAPI } from "./browser";
import App from "./App";

installBrowserAPI();

createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>
);
