import { ref } from "vue";
import { theme as serverTheme } from "./constants";
import "ace-builds";
import { themesByName } from "ace-builds/src-noconflict/ext-themelist";

const THEME_STORAGE_KEY = "fb-ark-theme";

function readStoredTheme(): UserTheme {
  try {
    const saved = localStorage.getItem(THEME_STORAGE_KEY);
    if (saved === "light" || saved === "dark" || saved === "jellyfin") {
      return saved;
    }
  } catch {
    // Ignore storage access errors in private browsing modes.
  }
  return "";
}

export const currentTheme = ref<UserTheme>(
  readStoredTheme() || serverTheme || "jellyfin"
);

export const getTheme = (): UserTheme => {
  return (
    (document.documentElement.className as UserTheme) ||
    currentTheme.value ||
    serverTheme ||
    "jellyfin"
  );
};

export const setTheme = (nextTheme: UserTheme, persist = false) => {
  const resolved: UserTheme = nextTheme || "jellyfin";
  document.documentElement.className = resolved;
  currentTheme.value = resolved;
  if (persist) {
    try {
      localStorage.setItem(THEME_STORAGE_KEY, resolved);
    } catch {
      // Ignore storage access errors.
    }
  }
};

export const initTheme = (): void => {
  const saved = readStoredTheme();
  setTheme(saved || serverTheme || "jellyfin", false);
};

export const isDarkTheme = (): boolean => {
  const active = currentTheme.value || getTheme();
  return active === "jellyfin" || active === "dark";
};

export const toggleTheme = (): void => {
  if (isDarkTheme()) {
    setTheme("light", true);
  } else {
    setTheme("jellyfin", true);
  }
};

export const getMediaPreference = (): UserTheme => {
  const hasDarkPreference = window.matchMedia(
    "(prefers-color-scheme: dark)"
  ).matches;
  return hasDarkPreference ? "jellyfin" : "light";
};

export const getEditorTheme = (themeName: string) => {
  if (!themeName.startsWith("ace/theme/")) {
    themeName = `ace/theme/${themeName}`;
  }
  const themeKey = themeName.replace("ace/theme/", "");
  if (themesByName[themeKey] !== undefined) {
    return themeName;
  } else if (isDarkTheme()) {
    return "ace/theme/twilight";
  } else {
    return "ace/theme/chrome";
  }
};
