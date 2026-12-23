import { docsLlms } from "@/lib/llms";

type Props = { params: Promise<{ slug: string[] }> };

export async function GET(_request: Request, { params }: Props) {
  const { slug } = await params;
  return (await docsLlms.serve(`/${slug.join("/")}`)) ?? new Response("Not found", { status: 404 });
}

export async function generateStaticParams() {
  return (await docsLlms.files())
    .filter((path) => path.endsWith(".md"))
    .map((path) => ({ slug: path.slice(1).split("/") }));
}
