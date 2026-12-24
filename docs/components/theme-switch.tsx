"use client";

import { Moon, Sun } from "lucide-react";
import { useTheme } from "next-themes";
import { useSyncExternalStore, type ComponentProps } from "react";
import { cn } from "@/lib/utils";

const subscribe = () => () => {};

export function ThemeSwitch({ className, ...props }: ComponentProps<"div">) {
  const { resolvedTheme, setTheme } = useTheme();
  const mounted = useSyncExternalStore(subscribe, () => true, () => false);

  return (
    <div
      {...props}
      role="group"
      aria-label="Color theme"
      className={cn("inline-flex items-center gap-1", className)}
    >
      {([
        ["light", "Light mode", Sun],
        ["dark", "Dark mode", Moon],
      ] as const).map(([theme, label, Icon]) => (
        <button
          key={theme}
          type="button"
          aria-label={label}
          aria-pressed={mounted && resolvedTheme === theme}
          disabled={!mounted}
          onClick={() => setTheme(theme)}
          className="rounded-md px-1.5 py-2 text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-pressed:bg-foreground/10 aria-pressed:text-foreground"
        >
          <Icon className="size-4" aria-hidden="true" />
        </button>
      ))}
    </div>
  );
}
