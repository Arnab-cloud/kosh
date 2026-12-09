import { useEffect, useState } from "react";

type Theme = "light" | "dark";
const KEY = "kosh.theme";
const dark = window.matchMedia("(prefers-color-scheme: dark)");

const current = (): Theme => {
  const saved = document.documentElement.dataset.theme;
  return saved === "light" || saved === "dark" ? saved : dark.matches ? "dark" : "light";
};

/** Follows the OS until the user picks one; the choice is then remembered. */
export function useTheme() {
  const [theme, setTheme] = useState<Theme>(current);

  useEffect(() => {
    const onChange = () => {
      if (!localStorage.getItem(KEY)) setTheme(dark.matches ? "dark" : "light");
    };
    dark.addEventListener("change", onChange);
    return () => dark.removeEventListener("change", onChange);
  }, []);

  const toggle = () => {
    const next: Theme = theme === "dark" ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    localStorage.setItem(KEY, next);
    setTheme(next);
  };

  return { theme, toggle };
}
