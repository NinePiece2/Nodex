"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";

export function CopyMarkdownButton({ markdown }: { markdown: string }) {
  const [status, setStatus] = useState<"idle" | "copying" | "copied" | "error">("idle");

  async function copyMarkdown() {
    setStatus("copying");
    try {
      await navigator.clipboard.writeText(markdown);
      setStatus("copied");
    } catch (error) {
      console.error("Could not copy Markdown:", error);
      setStatus("error");
    }
  }

  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button type="button" size="xs" variant="secondary" disabled={status === "copying"} onClick={copyMarkdown}>
        {status === "copied" ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
        {status === "copied" ? "Copied" : status === "copying" ? "Copying…" : "Copy Markdown"}
      </Button>
      {status === "error" && <span role="alert" className="text-sm text-foreground">Could not copy Markdown. Try again.</span>}
    </div>
  );
}
