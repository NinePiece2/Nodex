import { llms } from "fumadocs-core/source/llms";
import { source } from "@/lib/source";

export function markdownUrl(url: string) {
  return `/llms.mdx${url === "/" ? "/index" : url}.md`;
}

export const docsLlms = llms(source, {
  renderPage: (page) => page.data.getText("processed"),
  renderUrl: (item) => item.url.endsWith(".md") ? `/llms.mdx${item.url}` : item.url,
});
