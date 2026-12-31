import Box from "@mui/material/Box";
import Typography from "@mui/material/Typography";
import { APP_NAME } from "./appName";

export function NotFound() {
  return (
    <Box sx={{ py: 2 }}>
      <title>{`ページが見つかりません - ${APP_NAME}`}</title>
      <Typography variant="body2" sx={{ color: "text.secondary" }}>
        404
      </Typography>
      <Typography variant="h1" sx={{ mt: 0.25 }}>
        ページが見つかりません
      </Typography>
    </Box>
  );
}
