import type { MetadataRoute } from "next";
import { source } from "@/lib/source";
import { SITE, SUPPORT_URL } from "@/lib/shared";

export default function sitemap(): MetadataRoute.Sitemap {
  return [...source.getPages().map((page) => ({
    url: new URL(page.url, SITE).toString(),
  })), { url: new URL(SUPPORT_URL, SITE).toString() }];
}
