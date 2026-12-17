const number = new Intl.NumberFormat("hr-HR", { maximumFractionDigits: 0 });

export function formatNumber(value: number): string {
  return number.format(value);
}

export function formatSigned(value: number): string {
  const rounded = Math.round(value);
  return `${rounded > 0 ? "+" : rounded < 0 ? "−" : ""}${number.format(Math.abs(rounded))}`;
}

/** formatClock shows seconds since midnight as a time of day. */
export function formatClock(seconds: number): string {
  const minutes = Math.floor(seconds / 60);
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${pad(Math.floor(minutes / 60) % 24)}:${pad(minutes % 60)}`;
}

export function formatMinutes(seconds: number): string {
  return (seconds / 60).toLocaleString("hr-HR", { maximumFractionDigits: 1 });
}
