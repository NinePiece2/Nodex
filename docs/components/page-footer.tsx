import Link from "next/link";
import { EditOnGitHub } from "fumadocs-ui/layouts/docs/page";
import { Heart } from "lucide-react";
import { Avatar } from "radix-ui";
import { AUTHOR, SUPPORT_TITLE, SUPPORT_URL } from "@/lib/shared";

export function PageFooter({ editUrl, showSupport = true }: { editUrl: string; showSupport?: boolean }) {
  return (
    <div className="mt-4 flex flex-wrap items-center justify-between gap-4 border-t border-fd-border pt-5 text-sm">
      <EditOnGitHub href={editUrl} className="h-[34px] px-2.5 text-[13px]" />
      <div className="flex flex-wrap items-center gap-3">
        <span className="inline-flex items-center gap-2 text-fd-muted-foreground">
          Made by
          <a
            href={AUTHOR.url}
            className="inline-flex h-[34px] items-center gap-1.5 rounded-md border border-fd-border bg-fd-card px-1.5 pr-2.5 text-[13px] font-medium text-fd-foreground transition-colors hover:bg-fd-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fd-ring"
          >
            <Avatar.Root aria-hidden="true" className="inline-flex size-5 shrink-0 overflow-hidden rounded-full bg-fd-muted">
              <Avatar.Image src="https://github.com/NinePiece2.png" alt="" className="size-full object-cover" />
              <Avatar.Fallback className="flex size-full items-center justify-center text-[9px]">RS</Avatar.Fallback>
            </Avatar.Root>
            {AUTHOR.name}
          </a>
        </span>
        {showSupport && (
          <Link
            href={SUPPORT_URL}
            className="inline-flex h-[34px] items-center gap-1.5 rounded-md border border-fd-border bg-fd-card px-2.5 text-[13px] font-medium text-fd-foreground transition-colors hover:bg-fd-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fd-ring"
          >
            <Heart aria-hidden="true" className="size-3.5 text-rose-600 dark:text-rose-400" />
            {SUPPORT_TITLE}
          </Link>
        )}
      </div>
    </div>
  );
}
