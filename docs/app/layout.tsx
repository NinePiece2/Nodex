import type { Metadata } from "next";
import type { ReactNode } from "react";
import { RootProvider } from "fumadocs-ui/provider/next";
import "./global.css";
import { AUTHOR, DOCS_PATH, SITE, description } from '@/lib/shared';

export const metadata: Metadata = {
  title: { default: "Nodex", template: "%s | Nodex" },
  description: description,
  icons: {
    icon: { url: "/icon.svg", type: 'image/svg+xml' }
  },
  metadataBase: new URL(SITE),
  applicationName: "Nodex",
  authors: [{ name: AUTHOR.name, url: AUTHOR.url }],
  twitter: { card: 'summary_large_image' },
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body className="flex min-h-screen flex-col">
        <RootProvider>{children}</RootProvider>
      </body>
    </html>
  );
}
