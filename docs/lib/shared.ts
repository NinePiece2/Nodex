/** Where the docs are served. The Worker in worker/ answers every request under this path. */
export const SITE = 'https://nodex.romitsagu.com';
export const DOCS_PATH = '';
export const SUPPORT_URL = `${DOCS_PATH}/support`;
export const SUPPORT_TITLE = 'Support Nodex';
export const SUPPORT_DESCRIPTION = 'Ways to support Nodex development.';

export const description =
  'Documentation for Nodex, read-only Dell switch visibility in UniFi Network.';

export const AUTHOR = {
  id: 'https://romitsagu.com/',
  name: 'Romit Sagu',
  alternateName: 'NinePiece2',
  url: 'https://romitsagu.com/',
  sameAs: [
    'https://x.com/ninepiece2',
    'https://github.com/NinePiece2',
    'https://linkedin.com/in/romit-sagu',
  ],
} as const;

export const gitConfig = {
  user: 'NinePiece2',
  repo: 'Nodex',
  branch: 'main',
  /** Where the pages live in the repository. */
  contentDir: 'docs/content',
};

export const repoUrl = `https://github.com/${gitConfig.user}/${gitConfig.repo}`;

/** The page's Markdown twin, which the Worker serves at `<page>.md`. */
export function markdownUrl(url: string) {
  return url === DOCS_PATH ? `${DOCS_PATH}/index.md` : `${url}.md`;
}