const TOKEN_KEY = 'devhub_access_token';
const REFRESH_KEY = 'devhub_refresh_token';

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || '';
}

export function setTokens(access: string, refresh?: string) {
  localStorage.setItem(TOKEN_KEY, access);
  if (refresh) localStorage.setItem(REFRESH_KEY, refresh);
}

export function clearTokens() {
  localStorage.removeItem(TOKEN_KEY);
  localStorage.removeItem(REFRESH_KEY);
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
  options?: { params?: Record<string, any>; body?: any; skipAuth?: boolean },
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

  const isFormData = typeof FormData !== 'undefined' && options?.body instanceof FormData;
  const headers: Record<string, string> = {};
  if (options?.body !== undefined && !isFormData) {
    headers['Content-Type'] = 'application/json';
  }
  const token = getToken();
  if (token && !options?.skipAuth) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  const res = await fetch(url, {
    method,
    headers,
    body:
      options?.body === undefined
        ? undefined
        : isFormData
          ? options.body
          : JSON.stringify(options.body),
  });

  if (res.status === 401 && !options?.skipAuth) {
    clearTokens();
    if (window.location.pathname !== '/login') {
      window.location.href = '/login';
    }
    throw new ApiError('登录已过期，请重新登录', 401);
  }

  const text = await res.text();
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
  get: <T>(path: string, params?: Record<string, any>) => request<T>('GET', path, { params }),
  post: <T>(path: string, body?: any, skipAuth?: boolean) =>
    request<T>('POST', path, { body, skipAuth }),
  upload: <T>(path: string, formData: FormData) => request<T>('POST', path, { body: formData }),
};
