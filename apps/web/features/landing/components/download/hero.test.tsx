import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { createEnDict } from "../../i18n/en";
import type { LatestRelease } from "../../utils/github-release";
import { DownloadHero } from "./hero";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("../../i18n", () => ({ useLocale: () => ({ t: createEnDict(), locale: "en" }) }));

const MAC = { os: "mac", arch: "arm64", archConfident: true } as const;

// contango patch 12: the fork's feed offers one Mac build and no upstream links.
describe("DownloadHero with the fork feed", () => {
  const release: LatestRelease = {
    version: "0.14.1-contango.1",
    publishedAt: null,
    htmlUrl: null,
    forkOnly: true,
    assets: { macArm64Dmg: "https://srv.example.test/desktop/M-arm64.dmg" },
    sizes: {},
  };

  it("offers only our DMG, without the platform list or release notes link", () => {
    render(<DownloadHero detected={MAC} release={release} onStart={vi.fn()} />);
    const links = screen.getAllByRole("link");
    expect(links.map((a) => a.getAttribute("href"))).toEqual([release.assets.macArm64Dmg]);
    expect(screen.getByText("0.14.1-contango.1")).toBeInTheDocument();
    expect(document.getElementById("all-platforms")).toBeNull();
  });

  it("keeps the platform list for upstream releases", () => {
    render(<DownloadHero detected={MAC} release={{ ...release, forkOnly: undefined }} onStart={vi.fn()} />);
    expect(document.getElementById("all-platforms")).not.toBeNull();
  });
});
