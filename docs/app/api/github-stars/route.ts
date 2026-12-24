export const dynamic = "force-dynamic";

const DEFAULT_CACHE_SECONDS = 15 * 60;

let cachedStars: { stars: number; expiresAt: number } | undefined;
let pendingRequest: Promise<number | null> | undefined;

function cacheDurationSeconds(): number {
  const configured = process.env.GITHUB_STARS_CACHE_TTL_SECONDS;
  if (configured === undefined) return DEFAULT_CACHE_SECONDS;

  const seconds = Number(configured);
  if (
    !/^[1-9]\d*$/.test(configured) ||
    !Number.isSafeInteger(seconds) ||
    seconds > Math.floor((Number.MAX_SAFE_INTEGER - Date.now()) / 1000)
  ) {
    console.error("Invalid GITHUB_STARS_CACHE_TTL_SECONDS; using 900 seconds");
    return DEFAULT_CACHE_SECONDS;
  }
  return seconds;
}

async function fetchStars(): Promise<number | null> {
  const headers = new Headers({
    Accept: "application/vnd.github+json",
    "User-Agent": "nodex-docs",
  });
  if (process.env.GITHUB_TOKEN) {
    headers.set("Authorization", `Bearer ${process.env.GITHUB_TOKEN}`);
  }

  try {
    const response = await fetch(
      "https://api.github.com/repos/NinePiece2/Nodex",
      { headers, cache: "no-store", signal: AbortSignal.timeout(5000) },
    );
    if (!response.ok) {
      console.error(`GitHub star count request failed: ${response.status}`);
      return null;
    }

    const data: unknown = await response.json();
    if (
      typeof data !== "object" || data === null || !("stargazers_count" in data) ||
      typeof data.stargazers_count !== "number" ||
      !Number.isSafeInteger(data.stargazers_count) || data.stargazers_count < 0
    ) {
      console.error("GitHub star count response was invalid");
      return null;
    }

    const stars = data.stargazers_count;
    cachedStars = { stars, expiresAt: Date.now() + cacheDurationSeconds() * 1000 };
    return stars;
  } catch (error) {
    console.error("GitHub star count request failed:", error);
    return null;
  }
}

export async function GET() {
  let stars = cachedStars && Date.now() < cachedStars.expiresAt
    ? cachedStars.stars
    : undefined;

  if (stars === undefined) {
    pendingRequest ??= fetchStars().finally(() => {
      pendingRequest = undefined;
    });
    stars = (await pendingRequest) ?? undefined;
  }

  if (stars === undefined) {
    return Response.json({ error: "GitHub star count unavailable" }, {
      status: 502,
      headers: { "Cache-Control": "no-store" },
    });
  }

  return Response.json({ stars }, {
    headers: { "Cache-Control": "no-store" },
  });
}
