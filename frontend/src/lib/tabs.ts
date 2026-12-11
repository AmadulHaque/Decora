import type { ShellTab } from "./types";

export const HOME_TAB: ShellTab = { id: "home", kind: "home", title: "Home" };

/**
 * Home is a singleton tab. Keep the first Home tab in place, drop any restored
 * duplicates, and make sure a Home tab always exists. Non-home tabs keep their
 * exact order, labels and ids.
 */
export function normalizeTabs(tabs: ShellTab[]): ShellTab[] {
  let homeSeen = false;
  const out: ShellTab[] = [];
  for (const tab of tabs) {
    if (tab.kind === "home") {
      if (homeSeen) continue;
      homeSeen = true;
    }
    out.push(tab);
  }
  if (!homeSeen) out.unshift(HOME_TAB);
  return out;
}

export function sameTabs(a: ShellTab[], b: ShellTab[]): boolean {
  return a.length === b.length && a.every((tab, index) => tab.id === b[index].id);
}
