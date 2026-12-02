import type { ApiEnvelope } from '@/types/admin';
import { notify } from '@/utils/notify';
import { clearAdminSession, getAdminToken } from './authStorage';

export class AdminApiError extends Error {
  status: number;
  code: string;
  requestId?: string;

  constructor(status: number, code: string, msg: string, requestId?: string) {
    super(msg);
    this.name = 'AdminApiError';
    this.status = status;
    this.code = code;
    this.requestId = requestId;
  }
}

export interface HttpClientOptions {
  baseUrl?: string;
  onUnauthorized?: () => void;
  notifyError?: (msg: string) => void;
  fetchImpl?: typeof fetch;
}

export interface RequestOptions extends RequestInit {
  query?: Record<string, unknown>;
  skipAuth?: boolean;
  silent?: boolean;
}

function buildUrl(baseUrl: string, path: string, query?: Record<string, unknown>): string {
  const fullPath = `${baseUrl}${path}`;
  if (!query) {
    return fullPath;
  }
  const params = new URLSearchParams();
  Object.entries(query).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== '') {
      params.append(key, String(value));
    }
  });
  const qs = params.toString();
  return qs ? `${fullPath}?${qs}` : fullPath;
}

function redirectToLoginDefault(): void {
  if (typeof window === 'undefined') {
    return;
  }
  if (window.location.pathname !== '/login') {
    const redirect = encodeURIComponent(window.location.pathname + window.location.search);
    window.location.assign(`/login?redirect=${redirect}`);
  }
}

export class AdminHttpClient {
  private readonly baseUrl: string;
  private readonly onUnauthorized: () => void;
  private readonly notifyError: (msg: string) => void;
  private readonly fetchImpl: typeof fetch;

  constructor(options: HttpClientOptions = {}) {
    this.baseUrl = options.baseUrl ?? '/admin/api/v1';
    this.onUnauthorized = options.onUnauthorized ?? redirectToLoginDefault;
    this.notifyError = options.notifyError ?? ((msg: string) => {
      notify.error(msg);
    });
    this.fetchImpl = options.fetchImpl ?? globalThis.fetch.bind(globalThis);
  }

  private createHeaders(options: RequestOptions): Headers {
    const headers = new Headers(options.headers);
    if (!(options.body instanceof FormData) && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    if (!options.skipAuth) {
      const token = getAdminToken();
      if (token) {
        headers.set('Authorization', `Bearer ${token}`);
      }
    }
    return headers;
  }

  private handleUnauthorized(silent?: boolean): never {
    clearAdminSession();
    if (!silent) {
      this.notifyError('登录状态已失效，请重新登录');
    }
    this.onUnauthorized();
    throw new AdminApiError(401, 'UNAUTHORIZED', '登录状态已失效，请重新登录');
  }

  private async parseErrorBody(resp: Response): Promise<{ code: string; msg: string; requestId?: string }> {
    try {
      const body = (await resp.json()) as Partial<ApiEnvelope<unknown>>;
      return {
        code: body.code || `HTTP_${resp.status}`,
        msg: body.message || resp.statusText || '请求失败',
        requestId: body.requestId,
      };
    } catch {
      return {
        code: `HTTP_${resp.status}`,
        msg: resp.statusText || '请求失败',
      };
    }
  }

  async request<T>(path: string, options: RequestOptions = {}): Promise<T> {
    const url = buildUrl(this.baseUrl, path, options.query);
    const headers = this.createHeaders(options);

    const resp = await this.fetchImpl(url, {
      ...options,
      headers,
    });

    if (resp.status === 401) {
      this.handleUnauthorized(options.silent);
    }

    if (!resp.ok) {
      const parsed = await this.parseErrorBody(resp);
      if (!options.silent) {
        this.notifyError(parsed.msg);
      }
      throw new AdminApiError(resp.status, parsed.code, parsed.msg, parsed.requestId);
    }

    const envelope = (await resp.json()) as ApiEnvelope<T>;
    if (envelope.code && envelope.code !== 'OK') {
      const errMsg = envelope.message || '业务处理失败';
      if (!options.silent) {
        this.notifyError(errMsg);
      }
      throw new AdminApiError(resp.status, envelope.code, errMsg, envelope.requestId);
    }

    return envelope.data;
  }

  async downloadBlob(path: string, options: RequestOptions = {}): Promise<{ blob: Blob; filename: string }> {
    const url = buildUrl(this.baseUrl, path, options.query);
    const headers = this.createHeaders(options);

    const resp = await this.fetchImpl(url, {
      ...options,
      headers,
    });

    if (resp.status === 401) {
      this.handleUnauthorized(options.silent);
    }

    if (!resp.ok) {
      const parsed = await this.parseErrorBody(resp);
      if (!options.silent) {
        this.notifyError(parsed.msg);
      }
      throw new AdminApiError(resp.status, parsed.code, parsed.msg, parsed.requestId);
    }

    const disposition = resp.headers.get('Content-Disposition') || '';
    const match = /filename="?([^";]+)"?/i.exec(disposition);
    const filename = match?.[1] || 'export.csv';
    const blob = await resp.blob();
    return { blob, filename };
  }
}
