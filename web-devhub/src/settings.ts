// Storage can be blocked by browser policy. Never log tokens or write an
// alternate persistent copy; session-only values are cleared on navigation.
const memory = new Map<string, string | null>();
export function readSetting(key: string) {
  if (memory.has(key)) return memory.get(key);
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}
export function writeSetting(key: string, value: string | null) {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
    memory.delete(key);
  } catch {
    memory.set(key, value);
  }
}
