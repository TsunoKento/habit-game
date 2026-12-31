import { render, screen } from "@testing-library/react";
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
});
