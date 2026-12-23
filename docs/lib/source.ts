import { loader } from "fumadocs-core/source";
import { lucideIconsPlugin } from "fumadocs-core/source/plugins/lucide-icons";
import { defineDocs } from "fumadocs-mdx/macro";

const docs = defineDocs({
  dir: "content",
  docs: {
    postprocess: {
      includeProcessedMarkdown: {
        filterElement(node) {
          if (
            (node.type === "mdxJsxFlowElement" || node.type === "mdxJsxTextElement") &&
            ["div", "Card", "CardHeader", "CardTitle", "CardDescription", "CardContent", "Network", "SlidersHorizontal"].includes(node.name ?? "")
          ) {
            return "children-only";
          }
          return true;
        },
      },
    },
  },
});

export const source = loader(docs.toFumadocsSource(), {
  baseUrl: "/",
  plugins: [lucideIconsPlugin({ defaultIcon: "FileText" })],
});
