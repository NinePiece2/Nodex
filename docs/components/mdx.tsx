import defaultMdxComponents from "fumadocs-ui/mdx";
import { Network, SlidersHorizontal } from "lucide-react";
import type { MDXComponents } from "mdx/types";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

export function getMDXComponents(components?: MDXComponents) {
  return {
    ...defaultMdxComponents,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    Network,
    SlidersHorizontal,
    ...components,
  } satisfies MDXComponents;
}

export const useMDXComponents = getMDXComponents;

declare global {
  type MDXProvidedComponents = ReturnType<typeof getMDXComponents>;
}
