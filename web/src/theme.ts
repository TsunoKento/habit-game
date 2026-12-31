import { createTheme } from "@mui/material/styles";

// 値の意味は docs/design.md を参照。
export const theme = createTheme({
  palette: {
    primary: { main: "#2563eb" },
    success: { main: "#15803d" },
    error: { main: "#dc2626" },
    text: { primary: "#111111", secondary: "#6b7280" },
    divider: "#e5e5e5",
    background: { default: "#ffffff", paper: "#ffffff" },
  },
  shape: { borderRadius: 4 },
  typography: {
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
    fontWeightLight: 400,
    fontWeightMedium: 700,
    h1: { fontSize: "1rem", fontWeight: 700, lineHeight: 1.5 },
    body2: { fontSize: "0.75rem" },
    button: { fontSize: "0.75rem", textTransform: "none" },
  },
});
