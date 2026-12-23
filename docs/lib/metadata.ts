import type { Metadata } from "next";
import { SITE } from "@/lib/shared";

export function pageMetadata({
  title,
  description,
  path,
  markdownUrl,
}: {
  title: string;
  description?: string;
  path: string;
  markdownUrl?: string;
}): Metadata {
  const url = new URL(path, SITE).toString();
  const socialTitle = path === "/" ? title : `${title} | Nodex`;
  const image = { url: "/opengraph-image", width: 1200, height: 630, alt: "Nodex documentation" };

  return {
    title: path === "/" ? { absolute: title } : title,
    description,
    alternates: {
      canonical: url,
      ...(markdownUrl && { types: { "text/markdown": markdownUrl } }),
    },
    openGraph: {
      type: "website",
      siteName: "Nodex",
      url,
      title: socialTitle,
      description,
      images: [image],
    },
    twitter: {
      card: "summary_large_image",
      title: socialTitle,
      description,
      images: [image],
    },
  };
}
