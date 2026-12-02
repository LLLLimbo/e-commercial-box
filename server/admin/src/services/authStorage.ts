import type { AdminUser } from '@/types/admin';

const TOKEN_KEY = 'ozon_admin_access_token';
const ADMIN_USER_KEY = 'ozon_admin_profile';
const MOCK_MODE_KEY = 'ozon_admin_mock_mode';

const memoryFallback = new Map<string, string>();

function readItem(key: string): string | null {
  try {
    if (typeof window !== 'undefined' && typeof window.localStorage?.getItem === 'function') {
      return window.localStorage.getItem(key);
    }
  } catch {
    // fallback to memory map
  }
  return memoryFallback.get(key) ?? null;
}

function writeItem(key: string, value: string): void {
  memoryFallback.set(key, value);
  try {
    if (typeof window !== 'undefined' && typeof window.localStorage?.setItem === 'function') {
      window.localStorage.setItem(key, value);
    }
  } catch {
    // ignore storage quota/restricted errors
  }
}

function removeItem(key: string): void {
  memoryFallback.delete(key);
  try {
    if (typeof window !== 'undefined' && typeof window.localStorage?.removeItem === 'function') {
      window.localStorage.removeItem(key);
    }
  } catch {
    // ignore
  }
}

export function getAdminToken(): string | null {
  return readItem(TOKEN_KEY);
}

export function setAdminSession(token: string, admin: AdminUser): void {
  writeItem(TOKEN_KEY, token);
  writeItem(ADMIN_USER_KEY, JSON.stringify(admin));
}

export function getAdminProfile(): AdminUser | null {
  try {
    const raw = readItem(ADMIN_USER_KEY);
    return raw ? (JSON.parse(raw) as AdminUser) : null;
  } catch {
    return null;
  }
}

export function clearAdminSession(): void {
  removeItem(TOKEN_KEY);
  removeItem(ADMIN_USER_KEY);
}

export function isMockModeEnabled(): boolean {
  const stored = readItem(MOCK_MODE_KEY);
  if (stored !== null) {
    return stored === 'true';
  }
  return import.meta.env.VITE_ENABLE_MOCK === 'true';
}

export function setMockModeEnabled(enabled: boolean): void {
  writeItem(MOCK_MODE_KEY, enabled ? 'true' : 'false');
}
