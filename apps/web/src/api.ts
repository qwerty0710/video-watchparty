export class ApiError extends Error {
  constructor(
    public code: string,
    message: string,
    public status: number,
    public details: Record<string, unknown> = {},
  ) {
    super(message);
  }
}
export async function api<T>(
  path: string,
  body?: unknown,
  options: {
    method?: string;
    key?: string;
    operatorKey?: string;
    signal?: AbortSignal;
  } = {},
): Promise<T> {
  const response = await fetch("/api/v1" + path, {
    method: options.method || (body === undefined ? "GET" : "POST"),
    credentials: "same-origin",
    signal: options.signal,
    headers: {
      ...(body === undefined ? {} : { "Content-Type": "application/json" }),
      ...(body === undefined
        ? {}
        : { "Idempotency-Key": options.key || crypto.randomUUID() }),
      ...(options.operatorKey
        ? { "X-Demo-Operator-Key": options.operatorKey }
        : {}),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const result =
    response.status === 204 ? null : await response.json().catch(() => null);
  if (!response.ok)
    throw new ApiError(
      result?.error?.code || "REQUEST_FAILED",
      result?.error?.message || "The service could not complete this request.",
      response.status,
      result?.error || {},
    );
  return result as T;
}
export function errorText(error: unknown) {
  return error instanceof Error
    ? error.message
    : "Something went wrong. Try again.";
}
export const deviceSessionId = (() => {
  const k = "watch-party-device";
  let value = sessionStorage.getItem(k);
  if (!value) {
    value = crypto.randomUUID();
    sessionStorage.setItem(k, value);
  }
  return value;
})();
