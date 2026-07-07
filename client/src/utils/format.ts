export function fmtBytes(b: number): string {
  if (b === 0) return "—";
  if (b < 1024 * 1024) return `${(b / 1024).toFixed(1)} KB`;
  return `${(b / 1024 / 1024).toFixed(1)} MB`;
}

export function fmtMB(kb: number): string {
  return `${(kb / 1024).toFixed(0)} MB`;
}
