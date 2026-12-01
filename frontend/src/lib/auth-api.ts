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
  const response = await fetch(`${apiBaseURL}/api/v1/auth/logout`, {
    method: "POST",
    credentials: "include",
  });

  if (!response.ok) {
    const responseBody = (await response.json().catch(() => ({}))) as ErrorResponse;
    throw new Error(responseBody.error ?? "Не удалось завершить сессию. Повторите попытку.");
  }
  accessToken = null;
}

export async function getProfile(): Promise<Profile> {
  return sendProfileRequest("GET");
}

export async function updateProfile(username: string): Promise<Profile> {
  return sendProfileRequest("PATCH", undefined, { username });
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
  return (await sendMonitorRequest("GET")) as Monitor[];
}

export async function createMonitor(url: string, intervalValue: number, intervalUnit: Monitor["interval_unit"]): Promise<Monitor> {
  return (await sendMonitorRequest("POST", { url, interval_value: intervalValue, interval_unit: intervalUnit })) as Monitor;
}

async function sendProfileRequest(method: "GET" | "PATCH" | "POST", tokenOverride?: string, payload?: object | FormData, hasRetried = false, endpoint = "/api/v1/profile"): Promise<Profile> {
  const response = await sendAuthenticatedRequest(endpoint, {
    method,
    body: payload instanceof FormData ? payload : payload ? JSON.stringify(payload) : undefined,
    headers: payload instanceof FormData ? undefined : payload ? { "Content-Type": "application/json" } : undefined,
  }, hasRetried, tokenOverride);
  return (await response.json()) as Profile;
}

async function sendAvatarRequest(hasRetried = false): Promise<Blob> {
  const response = await sendAuthenticatedRequest("/api/v1/profile/avatar", {}, hasRetried);
  return response.blob();
}

async function sendFileUpload(formData: FormData, hasRetried = false): Promise<UploadedFile> {
  const response = await sendAuthenticatedRequest("/api/v1/files", {
    method: "POST",
    body: formData,
  }, hasRetried);
  return (await response.json()) as UploadedFile;
}

async function setAvatar(fileID: string): Promise<Profile> {
  return sendProfileRequest("PATCH", undefined, { file_id: fileID }, false, "/api/v1/profile/avatar");
}

async function sendTokenRequest(endpoint: string, payload?: object): Promise<AuthSession> {
  const response = await fetch(`${apiBaseURL}${endpoint}`, {
    method: "POST",
    credentials: "include",
    headers: payload ? { "Content-Type": "application/json" } : undefined,
    body: payload ? JSON.stringify(payload) : undefined,
  });

  const responseBody = (await response.json().catch(() => ({}))) as TokenResponse & ErrorResponse;
  if (!response.ok) {
    throw new Error(responseBody.error ?? "Не удалось выполнить запрос. Повторите попытку.");
  }

  return { accessToken: responseBody.access_token, expiresIn: responseBody.expires_in };
}

async function sendMonitorRequest(method: "GET" | "POST", payload?: object, hasRetried = false): Promise<Monitor[] | Monitor> {
  const response = await sendAuthenticatedRequest("/api/v1/monitors", {
    method,
    headers: payload ? { "Content-Type": "application/json" } : undefined,
    body: payload ? JSON.stringify(payload) : undefined,
  }, hasRetried);
  const responseBody: unknown = await response.json();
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

async function sendAuthenticatedRequest(endpoint: string, init: RequestInit = {}, hasRetried = false, tokenOverride?: string): Promise<Response> {
  const token = tokenOverride ?? accessToken ?? (await refreshSession()).accessToken;
  const response = await fetch(`${apiBaseURL}${endpoint}`, {
    ...init,
    credentials: "include",
    headers: { ...init.headers, Authorization: `Bearer ${token}` },
  });
  if (response.status === 401 && !hasRetried) {
    const session = await refreshSession();
    return sendAuthenticatedRequest(endpoint, init, true, session.accessToken);
  }
  if (!response.ok) {
    const responseBody = (await response.json().catch(() => ({}))) as ErrorResponse;
    throw new Error(responseBody.error ?? "Не удалось выполнить запрос. Повторите попытку.");
  }
  return response;
}
