import { APP_NAME } from "./appName";

export function NotFound() {
  return (
    <>
      <title>{`ページが見つかりません - ${APP_NAME}`}</title>
      <p>404</p>
      <h1>ページが見つかりません</h1>
    </>
  );
}
