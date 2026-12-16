declare const __APP_EDITION__: string | undefined;

export type Edition = "personal" | "public";

export const APP_EDITION: Edition =
  typeof __APP_EDITION__ !== "undefined" && __APP_EDITION__ === "public"
    ? "public"
    : "personal";

export const HAS_FINANCE = APP_EDITION !== "public";

export function hasFinanceForEdition(edition: Edition): boolean {
  return edition !== "public";
}
