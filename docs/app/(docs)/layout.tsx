import { DocsLayout } from "fumadocs-ui/layouts/docs";
import Image from "next/image";
import type { ReactNode } from "react";
import { SidebarFooter } from "@/components/sidebar-footer";
import { nodexMarkDataUrl } from "@/lib/nodex-logo";
import { source } from "@/lib/source";

export default function Layout({ children }: { children: ReactNode }) {
  return (
    <DocsLayout
      tree={source.getPageTree()}
      nav={{
        title: (
          <span className="flex items-center gap-2">
            <Image src={nodexMarkDataUrl} alt="" width={24} height={24} />
            <span className="text-base font-semibold tracking-tight">Nodex</span>
            <span className="text-fd-muted-foreground">Docs</span>
          </span>
        ),
        url: "/",
      }}
      sidebar={{ footer: <SidebarFooter /> }}
      themeSwitch={{ enabled: false }}
    >
      {children}
    </DocsLayout>
  );
}
