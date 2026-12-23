import { docsLlms } from "@/lib/llms";

export async function GET() {
  const response = await docsLlms.serve("/llms-full.txt");
  if (!response) throw new Error("Could not generate the complete documentation");
  return response;
}
