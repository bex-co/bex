import * as React from "react";
import { Slot } from "@radix-ui/react-slot";
import { cva, type VariantProps } from "class-variance-authority";

import { cn } from "@/common/lib/utils/utils.ts";

const buttonVariants = cva(
  "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-md text-sm font-medium transition-all disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg:not([class*='size-'])]:size-4 shrink-0 [&_svg]:shrink-0 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-invalid:outline-destructive aria-invalid:border-destructive cursor-pointer",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground hover:bg-primary/90",
        destructive:
          "bg-destructive text-white hover:bg-destructive/90 focus-visible:outline-destructive dark:bg-destructive/60",
        outline:
          "border bg-background shadow-xs hover:bg-accent hover:text-accent-foreground aria-expanded:bg-accent aria-expanded:text-accent-foreground dark:bg-input/30 dark:border-input dark:hover:bg-input/50 dark:aria-expanded:bg-input/50",
        secondary:
          "bg-secondary text-secondary-foreground hover:bg-secondary/80",
        ghost:
          "hover:bg-accent hover:text-accent-foreground dark:hover:bg-accent/50",
        link: "text-primary underline-offset-4 hover:underline",
      },
      size: {
        default: "h-9 px-4 py-2 has-[>svg]:px-3",
        sm: "h-8 rounded-md gap-1.5 px-3 has-[>svg]:px-2.5",
        lg: "h-10 rounded-md px-6 has-[>svg]:px-4",
        icon: "size-9",
        "icon-sm": "size-8",
        "icon-lg": "size-10",
      },
      // For a label some language makes wider than its card on a phone
      // (w6/488). The size's height is the floor, so one line keeps its box.
      wrap: {
        true: "h-auto shrink text-left whitespace-normal",
      },
    },
    compoundVariants: [
      { wrap: true, size: "default", class: "min-h-9 py-1.5" },
      { wrap: true, size: "sm", class: "min-h-8 py-1" },
      { wrap: true, size: "lg", class: "min-h-10 py-2" },
    ],
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

function Button({
  className,
  variant,
  size,
  wrap,
  asChild = false,
  loading = false,
  disabled,
  children,
  ...props
}: React.ComponentProps<"button"> &
  VariantProps<typeof buttonVariants> & {
    asChild?: boolean;
    loading?: boolean;
  }) {
  const Comp = asChild ? Slot : "button";
  const isLoading = loading && !asChild;

  return (
    <Comp
      data-slot="button"
      // HTML's own default submits the form around it: only a button that says
      // so may (w3-routine/351).
      type={asChild ? undefined : "button"}
      className={cn(
        buttonVariants({ variant, size, wrap, className }),
        isLoading && "relative",
      )}
      disabled={disabled || loading}
      {...props}
    >
      {isLoading ? (
        <>
          <span className="invisible inline-flex items-center gap-2">
            {children}
          </span>
          <span className="absolute inset-0 flex items-center justify-center">
            <span className="size-4 rounded-full border-2 border-current/30 border-t-current animate-spin [animation-duration:0.6s]" />
          </span>
        </>
      ) : (
        children
      )}
    </Comp>
  );
}
// eslint-disable-next-line
export { Button, buttonVariants };
