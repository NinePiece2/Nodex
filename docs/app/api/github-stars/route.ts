export const dynamic = "force-dynamic";

export async function GET() {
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
      return Response.json({ error: "GitHub star count unavailable" }, {
        status: 502,
        headers: { "Cache-Control": "no-store" },
      });
    }

    const data: unknown = await response.json();
    if (
      typeof data !== "object" || data === null || !("stargazers_count" in data) ||
      typeof data.stargazers_count !== "number" ||
      !Number.isSafeInteger(data.stargazers_count) || data.stargazers_count < 0
    ) {
      console.error("GitHub star count response was invalid");
      return Response.json({ error: "GitHub star count unavailable" }, {
        status: 502,
        headers: { "Cache-Control": "no-store" },
      });
    }

    return Response.json({ stars: data.stargazers_count }, {
      headers: { "Cache-Control": "public, max-age=300, s-maxage=3600" },
    });
  } catch (error) {
    console.error("GitHub star count request failed:", error);
    return Response.json({ error: "GitHub star count unavailable" }, {
      status: 502,
      headers: { "Cache-Control": "no-store" },
    });
  }
}
