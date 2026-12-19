// Branding is user-controlled: no fixed product logo is shipped. The default
// is an abstract mark used until the user picks their own icon.

const DEFAULT_SVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">
<defs><linearGradient id="decora" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#007264"/><stop offset="1" stop-color="#009b70"/></linearGradient></defs>
<rect width="32" height="32" rx="8" fill="url(#decora)"/>
<path d="M8 11.5l8-4 8 4-8 4z" fill="#ffffff" opacity="0.96"/>
<path d="M8 16l8 4 8-4" stroke="#ffffff" stroke-width="2" fill="none" stroke-linecap="round" opacity="0.82"/>
<path d="M8 20l8 4 8-4" stroke="#ffffff" stroke-width="2" fill="none" stroke-linecap="round" opacity="0.55"/>
</svg>`;

export const DEFAULT_BRAND_ICON = `data:image/svg+xml,${encodeURIComponent(DEFAULT_SVG)}`;

interface WailsRuntime {
  WindowSetTitle?: (title: string) => void;
  EventsOn?: (event: string, callback: (...args: unknown[]) => void) => () => void;
}

function runtime(): WailsRuntime | undefined {
  return (window as unknown as { runtime?: WailsRuntime }).runtime;
}

/** Applies the brand name to the window title and the icon to the favicon. */
export function applyBrand(name: string, icon?: string) {
  const title = name || "Decora";
  document.title = title;
  runtime()?.WindowSetTitle?.(title);

  let link = document.querySelector<HTMLLinkElement>("link[rel~='icon']");
  if (!link) {
    link = document.createElement("link");
    link.rel = "icon";
    document.head.appendChild(link);
  }
  link.href = icon || DEFAULT_BRAND_ICON;
}

export function onConfirmQuit(callback: () => void): () => void {
  const off = runtime()?.EventsOn?.("confirm-quit", callback);
  return typeof off === "function" ? off : () => undefined;
}
