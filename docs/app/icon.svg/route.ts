import { nodexMarkSvg } from "@/lib/nodex-logo";

export const dynamic = "force-static";

export function GET() {
  return new Response(nodexMarkSvg, {
    headers: { "Content-Type": "image/svg+xml" },
  });
}
