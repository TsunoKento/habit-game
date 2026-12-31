import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, test } from "vitest";
import { App } from "./App";

describe.each(["/no-such-page", "/days/2999-01-01", "/days/not-a-date"])("%s を開いたとき", (path) => {
  beforeEach(() => {
    window.history.replaceState(null, "", path);
    render(<App />);
  });

  test("404 画面を表示する", () => {
    expect(screen.getByText("404")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "ページが見つかりません" })).toBeTruthy();
  });

  test("ブラウザのタブに画面名とアプリ名を出す", () => {
    expect(document.title).toBe("ページが見つかりません - 習慣レベル");
  });

  test("URL を変えない", () => {
    expect(window.location.pathname).toBe(path);
  });

  test("アプリ名と、全画面へのタブを表示する", () => {
    const header = within(screen.getByRole("banner"));

    expect(header.getByText("習慣レベル")).toBeTruthy();
    expect(header.getAllByRole("link").map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["ダッシュボード", "/"],
      ["履歴", "/history"],
      ["実績", "/achievements"],
      ["設定", "/settings"],
    ]);
  });
});
