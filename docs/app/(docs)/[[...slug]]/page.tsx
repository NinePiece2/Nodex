import { getMDXComponents } from "@/components/mdx";
import { CopyMarkdownButton } from "@/components/copy-markdown-button";
import { PageFooter } from "@/components/page-footer";
import { PageOptions } from "@/components/page-options";
import { docsLlms, markdownUrl } from "@/lib/llms";
import { pageMetadata } from "@/lib/metadata";
import { gitConfig, repoUrl } from "@/lib/shared";
import { source } from "@/lib/source";
import { DocsBody, DocsDescription, DocsPage, DocsTitle } from "fumadocs-ui/layouts/docs/page";
import { createRelativeLink } from "fumadocs-ui/mdx";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

type Props = { params: Promise<{ slug?: string[] }> };

export default async function Page({ params }: Props) {
  const page = source.getPage((await params).slug);
  if (!page) notFound();

  const { body: MDX, toc } = await page.data.load();
  const markdown = await docsLlms.page(page);
  const file = `${gitConfig.contentDir}/${page.path.split("/").map(encodeURIComponent).join("/")}`;
  const githubUrl = `${repoUrl}/blob/${gitConfig.branch}/${file}`;
  const editUrl = `${repoUrl}/edit/${gitConfig.branch}/${file}`;
  return (
    <DocsPage toc={toc.filter((item) => item.depth > 1)} full={page.data.full}>
      <DocsTitle>{page.data.title}</DocsTitle>
      <DocsDescription className="mb-0">{page.data.description}</DocsDescription>
      <div className="flex flex-wrap items-center gap-2 border-b border-fd-border pb-5">
        <CopyMarkdownButton key={page.url} markdown={markdown} />
        <PageOptions githubUrl={githubUrl} markdownUrl={markdownUrl(page.url)} />
      </div>
      <DocsBody className="[&>h1:first-child]:hidden">
        <MDX components={getMDXComponents({ a: createRelativeLink(source, page) })} />
      </DocsBody>
      <PageFooter editUrl={editUrl} />
    </DocsPage>
  );
}

export function generateStaticParams() {
  return source.generateParams();
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const page = source.getPage((await params).slug);
  if (!page) notFound();
  return pageMetadata({
    title: page.data.title,
    description: page.data.description,
    path: page.url,
    markdownUrl: markdownUrl(page.url),
  });
}
