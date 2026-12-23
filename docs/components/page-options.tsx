"use client";

import { ChevronDown, ExternalLink, FileText } from "lucide-react";
import { DropdownMenu } from "radix-ui";
import { Button } from "@/components/ui/button";

export function PageOptions({ githubUrl, markdownUrl }: { githubUrl: string; markdownUrl: string }) {
  const itemClassName = "flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none data-[highlighted]:bg-accent data-[highlighted]:text-accent-foreground";

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <Button type="button" size="xs" variant="outline">
          Open
          <ChevronDown aria-hidden="true" />
        </Button>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="start"
          sideOffset={6}
          className="z-50 min-w-44 rounded-md border bg-popover p-1 text-popover-foreground shadow-md"
        >
          <DropdownMenu.Item asChild className={itemClassName}>
            <a href={githubUrl} target="_blank" rel="noopener noreferrer">
              <ExternalLink aria-hidden="true" className="size-4" />
              Open in GitHub
            </a>
          </DropdownMenu.Item>
          <DropdownMenu.Item asChild className={itemClassName}>
            <a href={markdownUrl} target="_blank" rel="noopener noreferrer">
              <FileText aria-hidden="true" className="size-4" />
              View as Markdown
            </a>
          </DropdownMenu.Item>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}
