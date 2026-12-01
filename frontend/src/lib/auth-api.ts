import axios, { AxiosError, AxiosRequestConfig, AxiosResponse } from "axios";

export type AuthMode = "login" | "register";

type TokenResponse = {
  access_token: string;
  expires_in: number;
  token_type: "Bearer";
};

type ErrorResponse = {
  error?: string;
};

export type AuthSession = {
  accessToken: string;
  expiresIn: number;
};

export type Profile = { email: string; username: string; avatar_url?: string };
export type Monitor = { id: string; url: string; interval_seconds: number; interval_value: number; interval_unit: "seconds" | "minutes" | "hours"; created_at: string };
type UploadedFile = { id: string; name: string; content_type: string; size: number; url: string };

const apiBaseURL = (process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080").replace(/\/$/, "");
const emailLikePattern = /@/;
let accessToken: string | null = null;
let refreshInFlight: Promise<AuthSession> | null = null;

type RetriableRequestConfig = AxiosRequestConfig & { _retry?: boolean; _skipAuthRefresh?: boolean };

const apiClient = axios.create({ baseURL: apiBaseURL, withCredentials: true });

apiClient.interceptors.request.use((config) => {
  if (accessToken) {
    config.headers.set("Authorization", `Bearer ${accessToken}`);
  }
  return config;
});

apiClient.interceptors.response.use(undefined, async (error: AxiosError) => {
  const config = error.config as RetriableRequestConfig | undefined;
  if (error.response?.status === 401 && config && !config._retry && !config._skipAuthRefresh) {
    config._retry = true;
    const session = await refreshSession();
    config.headers = { ...config.headers, Authorization: `Bearer ${session.accessToken}` };
    return apiClient.request(config);
  }
  return Promise.reject(error);
});

export async function authenticate(
  mode: AuthMode,
  input: { identity: string; email: string; username: string; password: string },
): Promise<AuthSession> {
  const endpoint = mode === "register" ? "/api/v1/auth/register" : "/api/v1/auth/login";
  const payload =
    mode === "register"
      ? { email: input.email, username: input.username, password: input.password }
      : emailLikePattern.test(input.identity)
        ? { email: input.identity, password: input.password }
        : { username: input.identity, password: input.password };

  const session = await sendTokenRequest(endpoint, payload);
  accessToken = session.accessToken;
  return session;
}

export async function refreshSession(): Promise<AuthSession> {
  if (refreshInFlight) return refreshInFlight;
  refreshInFlight = sendTokenRequest("/api/v1/auth/refresh").then((session) => {
    accessToken = session.accessToken;
    return session;
  }).catch((error) => {
    accessToken = null;
    throw error;
  }).finally(() => {
    refreshInFlight = null;
  });
  return refreshInFlight;
}

export async function logout(): Promise<void> {
  await sendRequest({ method: "POST", url: "/api/v1/auth/logout" }, "Не удалось завершить сессию. Повторите попытку.");
  accessToken = null;
}

export async function getProfile(): Promise<Profile> {
  return sendProfileRequest("GET");
}

export async function updateProfile(username: string): Promise<Profile> {
  return sendProfileRequest("PATCH", { username });
}

export async function uploadAvatar(file: File): Promise<Profile> {
  const formData = new FormData();
  formData.append("file", file);
  const uploaded = await sendFileUpload(formData);
  return setAvatar(uploaded.id);
}

export async function getAvatar(): Promise<Blob> {
  return sendAvatarRequest();
}

export async function getMonitors(): Promise<Monitor[]> {
  const response = await sendMonitorRequest("GET");
  if (!Array.isArray(response)) throw new Error("Некорректный ответ списка мониторинга.");
  return response;
}

export async function createMonitor(url: string, intervalValue: number, intervalUnit: Monitor["interval_unit"]): Promise<Monitor> {
  const response = await sendMonitorRequest("POST", { url, interval_value: intervalValue, interval_unit: intervalUnit });
  if (Array.isArray(response)) throw new Error("Некорректный ответ создания мониторинга.");
  return response;
}

async function sendProfileRequest(method: "GET" | "PATCH" | "POST", payload?: object | FormData, endpoint = "/api/v1/profile"): Promise<Profile> {
  const response = await sendAuthenticatedRequest<Profile>({
    method,
    url: endpoint,
    data: payload instanceof FormData ? payload : payload,
    headers: payload instanceof FormData ? undefined : payload ? { "Content-Type": "application/json" } : undefined,
  }, "Не удалось загрузить профиль. Повторите попытку.");
  return response.data;
}

async function sendAvatarRequest(): Promise<Blob> {
  const response = await sendAuthenticatedRequest<Blob>({ url: "/api/v1/profile/avatar", responseType: "blob" }, "Не удалось загрузить аватар.");
  return response.data;
}

async function sendFileUpload(formData: FormData): Promise<UploadedFile> {
  const response = await sendAuthenticatedRequest<UploadedFile>({
    method: "POST",
    url: "/api/v1/files",
    data: formData,
  }, "Не удалось загрузить файл.");
  return response.data;
}

async function setAvatar(fileID: string): Promise<Profile> {
  return sendProfileRequest("PATCH", { file_id: fileID }, "/api/v1/profile/avatar");
}

async function sendTokenRequest(endpoint: string, payload?: object): Promise<AuthSession> {
  const response = await sendRequest<TokenResponse>({
    method: "POST",
    url: endpoint,
    data: payload,
    headers: payload ? { "Content-Type": "application/json" } : undefined,
    _skipAuthRefresh: true,
  } as RetriableRequestConfig, "Не удалось выполнить запрос. Повторите попытку.");

  return { accessToken: response.data.access_token, expiresIn: response.data.expires_in };
}

async function sendMonitorRequest(method: "GET" | "POST", payload?: object): Promise<Monitor[] | Monitor> {
  const response = await sendAuthenticatedRequest<unknown>({
    method,
    url: "/api/v1/monitors",
    data: payload,
    headers: payload ? { "Content-Type": "application/json" } : undefined,
  }, "Не удалось загрузить точки мониторинга.");
  const responseBody = response.data;
  if (method === "GET") {
    if (!Array.isArray(responseBody)) throw new Error("Некорректный ответ списка мониторинга.");
    return responseBody.map(parseMonitor);
  }
  return parseMonitor(responseBody);
}

function parseMonitor(value: unknown): Monitor {
  if (typeof value !== "object" || value === null) throw new Error("Некорректный ответ мониторинга.");
  const candidate = value as Record<string, unknown>;
  if (
    typeof candidate.id !== "string" ||
    typeof candidate.url !== "string" ||
    typeof candidate.interval_seconds !== "number" ||
    !Number.isSafeInteger(candidate.interval_seconds) ||
    typeof candidate.interval_value !== "number" ||
    !Number.isSafeInteger(candidate.interval_value) ||
    !["seconds", "minutes", "hours"].includes(candidate.interval_unit as string) ||
    typeof candidate.created_at !== "string"
  ) {
    throw new Error("Некорректный ответ мониторинга.");
  }
  return {
    id: candidate.id,
    url: candidate.url,
    interval_seconds: candidate.interval_seconds,
    interval_value: candidate.interval_value,
    interval_unit: candidate.interval_unit as Monitor["interval_unit"],
    created_at: candidate.created_at,
  };
}

async function sendAuthenticatedRequest<T>(config: AxiosRequestConfig, fallback: string): Promise<AxiosResponse<T>> {
  if (!accessToken) await refreshSession();
  return sendRequest<T>(config, fallback);
}

async function sendRequest<T = unknown>(config: RetriableRequestConfig, fallback: string): Promise<AxiosResponse<T>> {
  try {
    return await apiClient.request<T>(config);
  } catch (error) {
    const responseError = error as AxiosError<ErrorResponse>;
    throw new Error(responseError.response?.data?.error ?? fallback);
  }
}
