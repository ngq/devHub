import { readSetting, writeSetting } from '@/settings';

const TOKEN_KEY = 'devhub_access_token';
const REFRESH_KEY = 'devhub_refresh_token';

export function getToken(): string {
  return readSetting(TOKEN_KEY) || '';
}

// Requests belong to the login that mounted this page. A storage change in
// another tab must not silently give its new credentials to existing forms.
let credential = getToken();
let session = new AbortController();

export function currentSession() {
  if (credential !== getToken()) session.abort();
  return session.signal;
}

export function onAccountChange() {
  if (credential === getToken()) return;
  session.abort();
  window.location.reload();
}

export function setTokens(access: string, refresh?: string) {
  session.abort();
  credential = access;
  session = new AbortController();
  writeSetting(TOKEN_KEY, access);
  if (refresh) writeSetting(REFRESH_KEY, refresh);
}

export function clearTokens() {
  session.abort();
  credential = '';
  writeSetting(TOKEN_KEY, null);
  writeSetting(REFRESH_KEY, null);
}

export interface ApiEnvelope<T = any> {
  code: number;
  message?: string;
  reason?: string;
  data: T;
}

export class ApiError extends Error {
  status: number;
  code?: number;
  payload?: any;
  constructor(message: string, status: number, code?: number, payload?: any) {
    super(message);
    this.status = status;
    this.code = code;
    this.payload = payload;
  }
}

async function request<T>(
  method: string,
  path: string,
  options?: { params?: object; body?: unknown; skipAuth?: boolean; signal?: AbortSignal },
): Promise<T> {
  let url = `/api/v1${path}`;
  if (options?.params) {
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(options.params)) {
      if (v !== undefined && v !== null && v !== '') qs.set(k, String(v));
    }
    const q = qs.toString();
    if (q) url += `?${q}`;
  }

  const headers: Record<string, string> = {};
  let body: FormData | string | undefined;
  if (options?.body instanceof FormData) {
    body = options.body;
  } else if (options?.body !== undefined) {
    headers['Content-Type'] = 'application/json';
    body = JSON.stringify(options.body);
  }
  const login = options?.skipAuth ? undefined : currentSession();
  if (login && credential) headers['Authorization'] = `Bearer ${credential}`;
  const res = await fetch(url, {
    signal: login && options?.signal ? AbortSignal.any([login, options.signal]) : login ?? options?.signal,
    method,
    headers,
    body,
  });

  if (login) {
    currentSession();
    login.throwIfAborted();
  }
  if (res.status === 401 && !options?.skipAuth) {
    clearTokens();
    if (window.location.pathname !== '/login') {
      window.location.href = '/login';
    }
    throw new ApiError('登录已过期，请重新登录', 401);
  }

  const text = await res.text();
  login?.throwIfAborted();
  let json: any = {};
  try {
    json = text ? JSON.parse(text) : {};
  } catch {
    throw new ApiError(text || `HTTP ${res.status}`, res.status);
  }

  if (!res.ok) {
    throw new ApiError(json.message || `请求失败 (${res.status})`, res.status, json.code, json);
  }
  if (typeof json.code === 'number' && json.code !== 0) {
    throw new ApiError(json.message || '操作失败', res.status, json.code, json);
  }
  return (json.data !== undefined ? json.data : json) as T;
}

export const http = {
  get: <T>(path: string, params?: object, signal?: AbortSignal) =>
    request<T>('GET', path, { params, signal }),
  post: <T>(path: string, body?: unknown, skipAuth?: boolean, signal?: AbortSignal) =>
    request<T>('POST', path, { body, skipAuth, signal }),
  upload: <T>(path: string, formData: FormData) => request<T>('POST', path, { body: formData }),
};
