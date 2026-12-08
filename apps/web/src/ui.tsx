import { Slot } from "@radix-ui/react-slot";
import { cva, type VariantProps } from "class-variance-authority";
import { clsx } from "clsx";
import { twMerge } from "tailwind-merge";
import type { ButtonHTMLAttributes, ReactNode } from "react";
const variants = cva("btn", {
  variants: {
    variant: {
      default: "btn-primary",
      secondary: "btn-secondary",
      ghost: "btn-ghost",
      danger: "btn-danger",
    },
  },
  defaultVariants: { variant: "default" },
});
export function Button({
  asChild = false,
  variant,
  className,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> &
  VariantProps<typeof variants> & { asChild?: boolean }) {
  const Component = asChild ? Slot : "button";
  return (
    <Component
      className={twMerge(clsx(variants({ variant }), className))}
      {...props}
    />
  );
}
export function ErrorNote({ children }: { children?: ReactNode }) {
  return children ? (
    <div role="alert" className="error-note">
      {children}
    </div>
  ) : null;
}
export function Pill({
  children,
  live = false,
}: {
  children: ReactNode;
  live?: boolean;
}) {
  return (
    <span className={"pill " + (live ? "pill-live" : "")}>
      {live && <span className="dot" />}
      {children}
    </span>
  );
}
export function Avatar({ name, className }: { name?: string; className: string }) {
  const label = name || "Party guest";
  let color = 0;
  for (const letter of label) {
    color = (Math.imul(color, 31) + letter.codePointAt(0)!) >>> 0;
  }
  return (
    <span className={clsx(className, "color-" + (color % 4))} aria-hidden="true">
      {Array.from(label)[0]}
    </span>
  );
}
export function Field({
  label,
  ...props
}: React.InputHTMLAttributes<HTMLInputElement> & { label: string }) {
  return (
    <label className="field">
      <span>{label}</span>
      <input {...props} />
    </label>
  );
}
export function Empty({
  title,
  children,
}: {
  title: string;
  children?: ReactNode;
}) {
  return (
    <div className="empty">
      <h2>{title}</h2>
      <p>{children}</p>
    </div>
  );
}
