import type { MainRendererMessageChannel } from "../shared/main-renderer-messages";
import type { PendingDesktopAuthManager } from "./auth-deep-link";

export const DESKTOP_PROTOCOL = "multica";

export function handleDesktopDeepLink(
  url: string,
  dispatch: (channel: MainRendererMessageChannel, payload: unknown) => void,
  pendingDesktopAuth: Pick<PendingDesktopAuthManager, "verifyCallback">,
): void {
  try {
    const parsed = new URL(url);
    if (parsed.protocol !== `${DESKTOP_PROTOCOL}:`) return;

    if (parsed.hostname === "auth" && parsed.pathname === "/callback") {
      const token = parsed.searchParams.get("token");
      const nonce = parsed.searchParams.get("nonce");
      const result = pendingDesktopAuth.verifyCallback(token, nonce);
      if (result.ok) {
        dispatch("auth:token", result.token);
      } else {
        console.warn(
          `[security] ignored auth deep link (${result.reason}) without a matching pending login nonce`,
        );
        dispatch("auth:callback-rejected", result.reason);
      }
      return;
    }

    if (parsed.hostname === "invite") {
      const id = parsed.pathname.replace(/^\//, "");
      if (id) dispatch("invite:open", decodeURIComponent(id));
      return;
    }

    // Keep the source instance so the renderer can validate it.
    if (parsed.hostname === "open" && (parsed.pathname === "/issue" || parsed.pathname === "/chat")) {
      dispatch("issue:open", url);
    }
  } catch {
    // Ignore malformed URLs.
  }
}
