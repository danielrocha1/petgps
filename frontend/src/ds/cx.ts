export const cx = (...c: (string | false | null | undefined | 0 | 0n)[]) => c.filter(Boolean).join(" ");
