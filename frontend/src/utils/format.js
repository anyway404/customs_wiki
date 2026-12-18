// Shared display formats. Dates always use the Swiss German locale (de-CH).

const LOCALE = "de-CH";

const dateOptions = { day: "2-digit", month: "2-digit", year: "numeric" };
const dateTimeOptions = { ...dateOptions, hour: "2-digit", minute: "2-digit" };

export function formatDate(value) {
  return new Date(value).toLocaleDateString(LOCALE, dateOptions);
}

export function formatDateTime(value) {
  return new Date(value).toLocaleString(LOCALE, dateTimeOptions);
}

export function formatSize(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
