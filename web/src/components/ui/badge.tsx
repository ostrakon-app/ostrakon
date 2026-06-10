import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"

import { cn } from "@/lib/utils"

const badgeVariants = cva(
  "inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-semibold transition-colors",
  {
    variants: {
      variant: {
        default:   "border-transparent bg-primary text-primary-foreground",
        secondary: "border-transparent bg-surface text-text-secondary",
        success:   "border-transparent bg-success/20 text-success",
        destructive: "border-transparent bg-error/20 text-error",
        warning:   "border-transparent bg-warning/20 text-warning",
        live:      "border-transparent bg-accent-live/20 text-accent-live",
        outline:   "border-border text-text-secondary",
      },
    },
    defaultVariants: { variant: "default" },
  }
)

export interface BadgeProps
  extends React.ComponentPropsWithoutRef<"div">,
    VariantProps<typeof badgeVariants> {}

function Badge({ className, variant, ...props }: BadgeProps) {
  return (
    <div className={cn(badgeVariants({ variant }), className)} {...props} />
  )
}

export { Badge, badgeVariants }
