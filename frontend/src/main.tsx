import React from "react";
import ReactDOM from "react-dom/client";
import "@carbon/styles/css/styles.css";
import { App } from "./App";
import "./styles/app.css";
import { installFormValidationFeedback } from "./validation/formFeedback";
import { installDatePickerOnClick } from "./utils/datePicker";

installFormValidationFeedback();
installDatePickerOnClick();

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
