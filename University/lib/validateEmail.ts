// Pragmatic email format check used before hitting the API. Mirrors the
// server-side rule: local part, single @, domain labels, and a 2-24 letter TLD.
const EMAIL_PATTERN = /^[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,24}$/;

export function isValidEmail(value: string): boolean {
  const email = value.trim();
  if (email.length > 254) return false;
  return EMAIL_PATTERN.test(email);
}
