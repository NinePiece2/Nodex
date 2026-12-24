import { PageFooter } from "@/components/page-footer";
import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { pageMetadata } from "@/lib/metadata";
import { gitConfig, repoUrl, SUPPORT_DESCRIPTION, SUPPORT_TITLE, SUPPORT_URL } from "@/lib/shared";
import { DocsBody, DocsDescription, DocsPage, DocsTitle } from "fumadocs-ui/layouts/docs/page";
import { MarkGithubIcon } from "@primer/octicons-react";
import { ExternalLink, Heart } from "lucide-react";

export const metadata = pageMetadata({ title: SUPPORT_TITLE, description: SUPPORT_DESCRIPTION, path: SUPPORT_URL });

export default function SupportPage() {
  return (
    <DocsPage toc={[{ title: "More ways to support", url: "#more-ways-to-support", depth: 2 }]}>
      <DocsTitle>{SUPPORT_TITLE}</DocsTitle>
      <DocsDescription>{SUPPORT_DESCRIPTION}</DocsDescription>
      <DocsBody>
        <p>Nodex is free and open source. If you find it useful, you can optionally support its development:</p>
        <div className="not-prose grid gap-4 sm:grid-cols-2">
          <a href="https://ko-fi.com/ninepiece2" target="_blank" rel="noopener noreferrer" className="group rounded-xl focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fd-ring">
            <Card className="h-full bg-muted/50 transition-[background-color,border-color,box-shadow] group-hover:border-ring/60 group-hover:bg-card group-hover:shadow-md dark:bg-card dark:group-hover:bg-accent">
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <Heart className="size-4 text-rose-600 dark:text-rose-400" aria-hidden="true" />
                  Leave a tip on Ko-fi
                  <ExternalLink className="ms-auto size-4 text-muted-foreground" aria-hidden="true" />
                </CardTitle>
                <CardDescription>Make a one-time contribution to support development.</CardDescription>
              </CardHeader>
            </Card>
          </a>
          <a href="https://github.com/sponsors/NinePiece2" target="_blank" rel="noopener noreferrer" className="group rounded-xl focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fd-ring">
            <Card className="h-full bg-muted/50 transition-[background-color,border-color,box-shadow] group-hover:border-ring/60 group-hover:bg-card group-hover:shadow-md dark:bg-card dark:group-hover:bg-accent">
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <MarkGithubIcon size={16} className="text-muted-foreground" aria-hidden="true" />
                  Sponsor on GitHub
                  <ExternalLink className="ms-auto size-4 text-muted-foreground" aria-hidden="true" />
                </CardTitle>
                <CardDescription>Support NinePiece2 through GitHub Sponsors.</CardDescription>
              </CardHeader>
            </Card>
          </a>
        </div>
        <h2 id="more-ways-to-support">More ways to support</h2>
        <p>Contributions beyond financial support are welcome too.</p>
        <div className="not-prose overflow-x-auto rounded-lg border">
          <table className="w-full min-w-80 text-left text-sm">
            <thead className="bg-muted/50 text-muted-foreground">
              <tr>
                <th scope="col" className="px-4 py-3 font-medium">Action</th>
                <th scope="col" className="px-4 py-3 font-medium">How it helps</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              <tr>
                <td className="px-4 py-3"><a className="font-medium underline underline-offset-4 hover:text-muted-foreground" href={repoUrl}>Star the repository</a></td>
                <td className="px-4 py-3 text-muted-foreground">Help others discover Nodex.</td>
              </tr>
              <tr>
                <td className="px-4 py-3"><a className="font-medium underline underline-offset-4 hover:text-muted-foreground" href={`${repoUrl}/issues/new`}>Open an issue</a></td>
                <td className="px-4 py-3 text-muted-foreground">Report a bug or suggest an improvement.</td>
              </tr>
              <tr>
                <td className="px-4 py-3"><a className="font-medium underline underline-offset-4 hover:text-muted-foreground" href={`${repoUrl}/compare`}>Create a pull request</a></td>
                <td className="px-4 py-3 text-muted-foreground">Contribute code or documentation.</td>
              </tr>
            </tbody>
          </table>
        </div>
      </DocsBody>
      <PageFooter editUrl={`${repoUrl}/edit/${gitConfig.branch}/docs/app/(docs)/support/page.tsx`} showSupport={false} />
    </DocsPage>
  );
}
