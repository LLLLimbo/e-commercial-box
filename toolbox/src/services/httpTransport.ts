import { detectClientPlatform, tauriBridge } from '@/services/tauriBridge';

export const APP_VERSION = __APP_VERSION__;

export interface ApiEnvelope<T> {
  code: string;
  message: string;
  data: T;
  requestId?: string;
}

let sessionAccessToken: string | null = null;
let sessionRefreshToken: string | null = null;
let sessionUserId: string | null = null;
let liveModePromise: Promise<boolean> | null = null;

export function setAuthSession(tokens: { userId: string; accessToken: string; refreshToken: string } | null): void {
  if (!tokens) {
    sessionAccessToken = null;
    sessionRefreshToken = null;
    sessionUserId = null;
    return;
  }
  sessionUserId = tokens.userId;
  sessionAccessToken = tokens.accessToken;
  sessionRefreshToken = tokens.refreshToken;
}

export function getAuthSession(): { userId: string | null; accessToken: string | null; refreshToken: string | null } {
  return { userId: sessionUserId, accessToken: sessionAccessToken, refreshToken: sessionRefreshToken };
}

export function resetLiveBackendDetection(): void {
  liveModePromise = null;
}

export const DEFAULT_API_BASE_URL = 'https://ecommercialbox.xzg.info';

export type TransportEnv = Record<string, string | boolean | undefined>;

function readImportMetaEnv(): TransportEnv | undefined {
  return (import.meta as unknown as { env?: TransportEnv }).env;
}

export function resolveApiBaseUrl(env: TransportEnv | undefined = readImportMetaEnv()): string {
  const raw = env?.VITE_API_BASE_URL;
  if (typeof raw === 'string' && raw.trim() !== '') {
    return raw.trim().replace(/\/+$/, '');
  }
  if (env?.PROD === true || env?.MODE === 'production') {
    return DEFAULT_API_BASE_URL;
  }
  return '';
}

export function isLiveBackendConfigured(env: TransportEnv | undefined = readImportMetaEnv()): boolean {
  if (env?.VITE_USE_MOCK === 'true' || env?.MODE === 'test') return false;
  return Boolean(
    (typeof env?.VITE_API_BASE_URL === 'string' && env.VITE_API_BASE_URL.trim() !== '') ||
      env?.VITE_USE_LIVE_API === 'true' ||
      env?.PROD === true ||
      env?.MODE === 'production',
  );
}

export function getApiBaseUrl(): string {
  return resolveApiBaseUrl();
}

export function generateIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `idem-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

export async function isLiveBackendEnabled(): Promise<boolean> {
  const env = readImportMetaEnv();
  if (env?.VITE_USE_MOCK === 'true' || env?.MODE === 'test') return false;
  if (isLiveBackendConfigured(env)) return true;
  if (typeof window === 'undefined' || typeof fetch !== 'function') return false;

  if (!liveModePromise) {
    liveModePromise = (async () => {
      try {
        const ctrl = new AbortController();
        const timer = window.setTimeout(() => ctrl.abort(), 900);
        const res = await fetch(`${getApiBaseUrl()}/healthz`, { signal: ctrl.signal });
        window.clearTimeout(timer);
        if (!res.ok) return false;
        const json = (await res.json()) as { code?: string };
        return json.code === 'OK';
      } catch {
        return false;
      }
    })();
  }
  return liveModePromise;
}

export function buildApiHeaders(method = 'GET', accessToken?: string | null): Headers {
  const headers = new Headers();
  headers.set('Content-Type', 'application/json');
  headers.set('X-Client-Version', APP_VERSION);
  headers.set('X-Client-Platform', detectClientPlatform());
  if (method !== 'GET' && method !== 'HEAD') {
    headers.set('Idempotency-Key', generateIdempotencyKey());
  }
  const token = accessToken ?? sessionAccessToken;
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }
  return headers;
}

async function tryRefreshTokens(): Promise<boolean> {
  if (!sessionRefreshToken) return false;
  try {
    const res = await fetch(`${getApiBaseUrl()}/api/v1/auth/refresh`, {
      method: 'POST',
      headers: buildApiHeaders('POST', null),
      body: JSON.stringify({ refreshToken: sessionRefreshToken, appVersion: APP_VERSION }),
    });
    if (!res.ok) return false;
    const envelope = (await res.json()) as ApiEnvelope<{
      accessToken: string;
      refreshToken: string;
      user: { id: string };
    }>;
    if (envelope.code !== 'OK') return false;
    sessionAccessToken = envelope.data.accessToken;
    sessionRefreshToken = envelope.data.refreshToken;
    sessionUserId = envelope.data.user.id;
    await tauriBridge.saveTokens({
      userId: envelope.data.user.id,
      accessToken: envelope.data.accessToken,
      refreshToken: envelope.data.refreshToken,
    });
    return true;
  } catch {
    return false;
  }
}

export async function apiRequest<T>(
  path: string,
  options: RequestInit & { skipAuthRetry?: boolean } = {},
): Promise<T> {
  const method = (options.method || 'GET').toUpperCase();
  const res = await fetch(`${getApiBaseUrl()}${path}`, {
    ...options,
    headers: buildApiHeaders(method, sessionAccessToken),
  });

  if (res.status === 401 && !options.skipAuthRetry && (await tryRefreshTokens())) {
    return apiRequest<T>(path, { ...options, skipAuthRetry: true });
  }

  if (res.status === 204) {
    return null as T;
  }

  const body = (await res.json()) as ApiEnvelope<T>;
  if (!res.ok || (body.code && body.code !== 'OK')) {
    const prefix = body.code ? `${body.code}: ` : '';
    throw new Error(`${prefix}${body.message || `HTTP ${res.status}`}`);
  }
  return body.data;
}

export async function apiRawGetJson<T>(path: string): Promise<{ status: number; data: T | null }> {
  const res = await fetch(`${getApiBaseUrl()}${path}`, {
    method: 'GET',
    headers: buildApiHeaders('GET', sessionAccessToken),
  });
  if (res.status === 204) {
    return { status: 204, data: null };
  }
  const data = (await res.json()) as T;
  if (!res.ok) {
    throw new Error(`HTTP ${res.status}`);
  }
  return { status: res.status, data };
}
