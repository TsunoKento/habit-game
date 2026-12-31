import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  test: {
    environment: "jsdom",
    // false だと、Testing Library がテストごとの後片付けを自動で行わない。
    globals: true,
  },
});
