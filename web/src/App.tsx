import Box from "@mui/material/Box";
import CssBaseline from "@mui/material/CssBaseline";
import { ThemeProvider } from "@mui/material/styles";
import { BrowserRouter, Route, Routes } from "react-router";
import { Header } from "./Header";
import { CONTENT_WIDTH } from "./layout";
import { NotFound } from "./NotFound";
import { theme } from "./theme";

export function App() {
  return (
    <ThemeProvider theme={theme}>
      <CssBaseline />
      <BrowserRouter>
        <Header />
        <Box component="main" sx={{ maxWidth: CONTENT_WIDTH, mx: "auto", px: 2, pb: 5 }}>
          <Routes>
            <Route path="*" element={<NotFound />} />
          </Routes>
        </Box>
      </BrowserRouter>
    </ThemeProvider>
  );
}
