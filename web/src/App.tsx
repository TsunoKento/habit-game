import { BrowserRouter, Route, Routes } from "react-router";
import { NotFound } from "./NotFound";

export function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="*" element={<NotFound />} />
      </Routes>
    </BrowserRouter>
  );
}
