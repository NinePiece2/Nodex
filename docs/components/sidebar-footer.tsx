"use client";

import { Heart } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { GithubStars } from "@/components/github-stars";
import { ThemeSwitch } from "@/components/theme-switch";
import { repoUrl, SUPPORT_TITLE, SUPPORT_URL } from "@/lib/shared";

export function SidebarFooter() {
  const active = usePathname() === SUPPORT_URL;

  return (
    <div className="flex flex-col gap-2 pt-2">
      <div className="flex items-center rounded-lg border bg-fd-secondary/50 p-0.5 text-fd-muted-foreground">
        <a
          href={repoUrl}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex h-9 items-center rounded-md px-2 transition-colors hover:bg-fd-accent hover:text-fd-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fd-ring"
        >
          <GithubStars />
        </a>
        <ThemeSwitch className="ms-auto px-1" />
      </div>
      <Link
        href={SUPPORT_URL}
        aria-current={active ? "page" : undefined}
        data-active={active}
        className="flex items-center gap-2 rounded-lg border bg-fd-secondary/50 px-2.5 py-2.5 text-sm text-fd-muted-foreground transition-colors hover:bg-fd-accent hover:text-fd-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fd-ring data-[active=true]:bg-fd-primary/10 data-[active=true]:text-fd-primary"
      >
        <Heart aria-hidden="true" className="size-4 text-rose-600 dark:text-rose-400" />
        {SUPPORT_TITLE}
      </Link>
    </div>
  );
}
