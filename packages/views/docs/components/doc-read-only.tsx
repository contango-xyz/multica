"use client";
import { Lock } from "@multica/ui/icons";
import { useT } from "../../i18n";

/** Above a doc that mirrors content kept elsewhere (contango patch 52). */
export function DocReadOnlyBanner() {
  const { t } = useT("docs");
  return (
    <div
      role="note"
      data-doc-read-only
      className="flex items-center gap-2 border-b bg-muted/40 px-6 py-1.5 text-caption text-muted-foreground"
    >
      <Lock aria-hidden="true" className="size-3.5 shrink-0" />
      <span className="min-w-0">{t(($) => $.read_only.banner)}</span>
    </div>
  );
}
