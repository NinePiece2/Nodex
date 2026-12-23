import { source } from "@/lib/source";
import { SUPPORT_DESCRIPTION, SUPPORT_TITLE, SUPPORT_URL } from "@/lib/shared";
import { findPath } from "fumadocs-core/page-tree";
import { createSearchAPI } from "fumadocs-core/search/server";

export const { GET } = createSearchAPI("advanced", {
  indexes: async () => {
    const tree = source.getPageTree();
    const pages = await Promise.all(source.getPages().map(async (page) => {
      const path = findPath(tree.children, (node) => node.type === "page" && node.url === page.url, {
        includeSeparator: true,
      });
      const breadcrumbs = [tree.name, ...(path ?? []).slice(0, -1).map((node) => node.name)]
        .filter((name): name is string => typeof name === "string" && name.length > 0);

      return {
        id: page.url,
        title: page.data.title,
        description: page.data.description,
        url: page.url,
        breadcrumbs,
        structuredData: await page.data.structuredData(),
      };
    }));

    return [...pages, {
      id: SUPPORT_URL,
      title: SUPPORT_TITLE,
      description: SUPPORT_DESCRIPTION,
      url: SUPPORT_URL,
      structuredData: {
        headings: [{ id: "more-ways-to-support", content: "More ways to support" }],
        contents: [{
          heading: undefined,
          content: "Support Nodex with a tip on Ko-fi, sponsorship on GitHub, or by contributing to the project.",
        }, {
          heading: "more-ways-to-support",
          content: "Star the repository, open an issue, or create a pull request to contribute code or documentation.",
        }],
      },
    }];
  },
});
