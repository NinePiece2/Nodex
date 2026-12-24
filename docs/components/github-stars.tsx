"use client";

import { MarkGithubIcon } from "@primer/octicons-react";
import { Star } from "lucide-react";
import { useEffect, useState } from "react";

export function GithubStars() {
  const [stars, setStars] = useState<number | "loading" | "error">("loading");

  useEffect(() => {
    const controller = new AbortController();

    async function loadStars() {
      try {
        const response = await fetch("/api/github-stars", { signal: controller.signal });
        if (!response.ok) throw new Error(`Star count request failed: ${response.status}`);
        const data: unknown = await response.json();
        if (
          typeof data !== "object" || data === null || !("stars" in data) ||
          typeof data.stars !== "number" || !Number.isSafeInteger(data.stars) || data.stars < 0
        ) {
          throw new Error("Invalid star count response");
        }
        setStars(data.stars);
      } catch (error) {
        if (controller.signal.aborted) return;
        console.error("Could not load GitHub stars:", error);
        setStars("error");
      }
    }

    void loadStars();
    return () => controller.abort();
  }, []);

  return (
    <span data-github-stars className="inline-flex items-center gap-1.5 whitespace-nowrap text-xs">
      <MarkGithubIcon size={16} aria-hidden="true" />
      <span className="sr-only">GitHub repository, </span>
      <Star className="size-3.5" aria-hidden="true" />
      {typeof stars === "number" ? (
        <span aria-label={`${stars.toLocaleString()} GitHub stars`}>{new Intl.NumberFormat(undefined, { notation: "compact" }).format(stars)}</span>
      ) : (
        <span>{stars === "loading" ? "Loading stars" : "Stars unavailable"}</span>
      )}
    </span>
  );
}
