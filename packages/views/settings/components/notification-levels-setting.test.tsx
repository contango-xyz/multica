import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { I18nProvider } from "@multica/core/i18n/react";
import { notificationPreferenceKeys } from "@multica/core/notification-preferences/queries";
import enSettings from "../../locales/en/settings.json";
import frSettings from "../../locales/fr/settings.json";
import { NotificationLevelsSetting } from "./notification-levels-setting";

vi.mock("@multica/core/hooks", () => ({ useWorkspaceId: () => "ws-a" }));
const { mutate } = vi.hoisted(() => ({ mutate: vi.fn() }));
vi.mock("@multica/core/notification-preferences/levels", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@multica/core/notification-preferences/levels")>()),
  useUpdateNotificationLevel: () => ({ mutate }),
}));

afterEach(() => {
  cleanup();
  mutate.mockReset();
});

function renderLevels(locale: "en" | "fr", preferences: Record<string, string> = {}) {
  const qc = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity } } });
  qc.setQueryData(notificationPreferenceKeys.all("ws-a"), {
    workspace_id: "ws-a",
    preferences,
    categories: [
      { key: "mentions", label: "Mentions", default: "normal" },
      { key: "from_a_newer_server", label: "Newer category", default: "low" },
    ],
  });
  render(
    <QueryClientProvider client={qc}>
      <I18nProvider locale={locale} resources={{ en: { settings: enSettings }, fr: { settings: frSettings } }}>
        <NotificationLevelsSetting />
      </I18nProvider>
    </QueryClientProvider>,
  );
}

describe("NotificationLevelsSetting", () => {
  it("names known categories in the reader's language and keeps the server's name for others", () => {
    renderLevels("fr");
    expect(screen.getByRole("combobox", { name: "Mentions" })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Newer category" })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Notifications téléphone à partir de" })).toBeInTheDocument();
  });

  it("stores the default as unset, so a later default change still applies", async () => {
    const user = userEvent.setup();
    renderLevels("en", { level_mentions: "high" });
    await user.click(screen.getByRole("combobox", { name: "Mentions" }));
    await user.click(await screen.findByRole("option", { name: "Normal" }));
    expect(mutate).toHaveBeenCalledWith({ key: "level_mentions", value: "" }, expect.anything());
  });
});
