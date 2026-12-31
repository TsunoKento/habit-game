import Box from "@mui/material/Box";
import Typography from "@mui/material/Typography";
import { APP_NAME } from "./appName";
import { CONTENT_WIDTH } from "./layout";

const TABS = [
  { label: "ダッシュボード", href: "/" },
  { label: "履歴", href: "/history" },
  { label: "実績", href: "/achievements" },
  { label: "設定", href: "/settings" },
];

export function Header() {
  return (
    <Box component="header" sx={{ borderBottom: 1, borderColor: "divider" }}>
      <Box
        sx={{
          maxWidth: CONTENT_WIDTH,
          mx: "auto",
          px: 2,
          pt: 1.5,
          display: "flex",
          justifyContent: "space-between",
          alignItems: "center",
        }}
      >
        <Typography sx={{ fontWeight: 700 }}>{APP_NAME}</Typography>
        {/* MUI の Tabs は使わない。中身は別の画面へのリンクなのに role="tab" になり、
            キーボードの Tab キーでは1つのリンクにしか移れない。 */}
        <Box component="nav" sx={{ display: "flex" }}>
          {TABS.map(({ label, href }) => (
            // 未移行の画面は Go が返すため、React Router の Link では開けない。
            <Typography
              key={href}
              component="a"
              href={href}
              variant="button"
              sx={{
                height: 40,
                px: 1.5,
                py: 1,
                lineHeight: "24px",
                color: "text.secondary",
                textDecoration: "none",
                "&:hover": { color: "text.primary" },
              }}
            >
              {label}
            </Typography>
          ))}
        </Box>
      </Box>
    </Box>
  );
}
