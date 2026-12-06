import { forwardRef, type ButtonHTMLAttributes, type ReactNode } from "react";
import { Loader2 } from "lucide-react";
import { cx } from "./cx";

export type ButtonVariant = "primary" | "secondary" | "outline" | "ghost" | "danger" | "accent";
export type ButtonSize = "sm" | "md" | "lg";

const variants: Record<ButtonVariant, string> = {
  primary: "bg-primary text-on-primary hover:bg-primary-hover shadow-xs",
  secondary: "bg-secondary text-on-secondary hover:bg-secondary-hover shadow-xs",
  accent: "bg-peach text-navy hover:brightness-95 shadow-xs",
  outline: "border border-line-strong bg-surface text-fg hover:bg-surface-2 hover:border-fg-3/40",
  ghost: "text-fg-2 hover:bg-sunken hover:text-fg",
  danger: "bg-danger text-white hover:brightness-95 shadow-xs dark:text-navy",
};
const sizes: Record<ButtonSize, string> = {
  sm: "h-8 px-3 text-[13px] gap-1.5 rounded-md",
  md: "h-10 px-4 text-sm gap-2 rounded-lg",
  lg: "h-12 px-5 text-[15px] gap-2 rounded-xl",
};

type Props = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
  icon?: ReactNode;
  block?: boolean;
};

/** Botão padrão. `loading` desabilita o clique (evita envio duplicado). */
export const Button = forwardRef<HTMLButtonElement, Props>(function Button(
  { variant = "primary", size = "md", loading, icon, block, className, children, disabled, type = "button", ...p },
  ref
) {
  return (
    <button
      ref={ref}
      type={type}
      {...p}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={cx(
        "inline-flex select-none items-center justify-center font-semibold whitespace-nowrap transition-[background,box-shadow,transform,color] duration-150 active:scale-[0.98] disabled:opacity-55 disabled:active:scale-100",
        variants[variant], sizes[size], block && "w-full", className
      )}
    >
      {loading ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden /> : icon}
      {children}
    </button>
  );
});

type IconButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & { label: string; variant?: "ghost" | "outline" | "primary"; size?: "sm" | "md" };

/** Botão só com ícone. `label` é obrigatório (acessibilidade + tooltip nativo). Área de toque ≥ 40px. */
export const IconButton = forwardRef<HTMLButtonElement, IconButtonProps>(function IconButton(
  { label, variant = "ghost", size = "md", className, children, type = "button", ...p },
  ref
) {
  return (
    <button
      ref={ref}
      type={type}
      aria-label={label}
      title={label}
      {...p}
      className={cx(
        "inline-flex shrink-0 items-center justify-center rounded-lg transition-colors duration-150 disabled:opacity-50",
        size === "sm" ? "h-8 w-8" : "h-10 w-10",
        variant === "ghost" && "text-fg-2 hover:bg-sunken hover:text-fg",
        variant === "outline" && "border border-line bg-surface text-fg-2 hover:text-fg hover:bg-surface-2",
        variant === "primary" && "bg-primary text-on-primary hover:bg-primary-hover",
        className
      )}
    >
      {children}
    </button>
  );
});
