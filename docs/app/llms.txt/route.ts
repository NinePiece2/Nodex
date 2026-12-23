import { docsLlms } from "@/lib/llms";

export async function GET() {
  const response = await docsLlms.serve("/llms.txt");
  if (!response) throw new Error("Could not generate the documentation index");
  return response;
}
