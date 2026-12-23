export type WebLinkDecision =
  | { kind: "route"; path: string }
  | { kind: "focus" }
  | { kind: "external" };

// Paths on our host that are not app routes: `/` (no destination), `/login`
// (pushing it through the navigation adapter logs the user out), and the
// server's `/desktop/*` downloads and `/api/*` endpoints.
function isFocusOnlyPath(pathname: string): boolean {
  return (
    pathname === "/" ||
    pathname === "/login" ||
    /^\/(?:desktop|api)(?:\/|$)/.test(pathname)
  );
}

function routeOrFocus(pathname: string, path: string): WebLinkDecision {
  return isFocusOnlyPath(pathname) ? { kind: "focus" } : { kind: "route", path };
}

// A path handed over by a `multica://open?path=` link: exactly one leading
// `/` (no `//host`, absolute URLs or empty), no control characters (the URL
// parser silently strips tab/CR/LF, which could turn `/\t/host` into
// `//host`), and not a focus-only path. The routed path is taken from the
// parsed URL, which must stay on the fixed base host. Anything that throws
// only focuses.
function hasControlChar(s: string): boolean {
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c <= 0x1f || c === 0x7f) return true;
  }
  return false;
}

const PATH_BASE = "http://localhost";

// `multica://open?path=` has no pathname. Upstream's `multica://open/issue`
// and `multica://open/chat` share the `open` host and stay upstream's.
export function isOpenPathLink(url: URL): boolean {
  return url.hostname === "open" && (url.pathname === "" || url.pathname === "/");
}

export function decideAppPath(path: string): WebLinkDecision {
  if (hasControlChar(path)) return { kind: "focus" };
  if (!/^\/(?![/\\])/.test(path)) return { kind: "focus" };
  try {
    const u = new URL(path, PATH_BASE);
    if (u.host !== new URL(PATH_BASE).host) return { kind: "focus" };
    return routeOrFocus(u.pathname, `${u.pathname}${u.search}${u.hash}`);
  } catch {
    return { kind: "focus" };
  }
}

// Links a link router (e.g. Choosy) hands to the app. A URL on our host is
// never handed back to the OS: a router rule "our host -> Multica" would send
// it straight back here, forever. Such URLs either route in-app or only bring
// the app forward. Without runtime config our host is unknown, so every link
// only focuses. Everything on another host goes to the default browser.
export function decideWebLink(url: string, appUrl: string | null): WebLinkDecision {
  if (!appUrl) return { kind: "focus" };
  let u: URL;
  try {
    u = new URL(url);
  } catch {
    return { kind: "external" };
  }
  // Same host over http or https counts as ours: an http link would otherwise
  // fail an origin check and loop through the router.
  const ours =
    (u.protocol === "https:" || u.protocol === "http:") &&
    u.hostname === new URL(appUrl).hostname;
  if (!ours) return { kind: "external" };
  return routeOrFocus(u.pathname, `${u.pathname}${u.search}${u.hash}`);
}
