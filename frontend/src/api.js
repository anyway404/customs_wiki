// Single place for talking to the Go backend. Every request returns the
// parsed JSON body or throws an ApiError whose message can be shown to the
// user as is: the backend's own error text, the caller's fallback message,
// or "Backend nicht erreichbar." when the request never got an answer.

export const BACKEND_UNREACHABLE = "Backend nicht erreichbar.";

export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

export function isBackendUnreachable(error) {
  return error instanceof ApiError && error.status === 0;
}

async function request(url, init, errorMessage) {
  let response;
  try {
    response = await fetch(url, init);
  } catch (error) {
    if (error.name === "AbortError") throw error;
    throw new ApiError(BACKEND_UNREACHABLE, 0);
  }

  // Some endpoints answer without a body (e.g. 204 after a delete).
  const data = await response.json().catch((error) => {
    if (error.name === "AbortError") throw error;
    return {};
  });
  if (!response.ok) {
    throw new ApiError(data.error || errorMessage || "Anfrage fehlgeschlagen.", response.status);
  }
  return data;
}

// options: { signal, errorMessage } — errorMessage is used when the backend
// answers with an error status but without an error text.
export function apiGet(url, { signal, errorMessage } = {}) {
  return request(url, { signal }, errorMessage);
}

// body may be a plain object (sent as JSON), FormData (sent as multipart, the
// browser sets the boundary header) or undefined (no body).
export function apiSend(url, method, body, { errorMessage } = {}) {
  const init = { method };
  if (body instanceof FormData) {
    init.body = body;
  } else if (body !== undefined) {
    init.headers = { "Content-Type": "application/json" };
    init.body = JSON.stringify(body);
  }
  return request(url, init, errorMessage);
}

// Opens a document with its default program on this PC.
export function openDocument(path) {
  return apiSend("/api/documents/open", "POST", { path }, { errorMessage: "Dokument konnte nicht geöffnet werden." });
}
