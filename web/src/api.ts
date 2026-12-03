import type { components } from "./contract";

type Schemas = components["schemas"];
export type Status = Schemas["Entry"]["status"];
export type Progress = {
  season?: number | null;
  episode?: number | null;
  percent?: number | null;
  minutes?: number | null;
  rating?: number | null;
};
export type Entry = Schemas["Entry"] &
  Progress & { kind: string; year?: number; creator?: string };
export type Suggestion = Omit<Schemas["Suggestion"], "kind"> & {
  kind: string;
  id?: string;
};
export type Results = Omit<Schemas["Search"], "results"> & {
  results: Suggestion[];
};
export type Session = { handle: string; csrf: string };
export type LibraryPage = { entries: Entry[]; nextCursor: string | null };

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(
    path.startsWith("/auth/") ? path : "/api/v1" + path,
    {
      credentials: "same-origin",
      cache: "no-store",
      ...init,
    },
  );
  if (!response.ok) {
    const problem = await response.json().catch(() => ({}));
    const messages: Record<number, string> = {
      401: "Sign in to continue.",
      403: "Refresh the page and try again.",
      404: "This item is unavailable.",
      412: "Someone edited this item. Check your draft and save again.",
      422: "Check the values and try again.",
      429: "Too many requests. Try again shortly.",
      503: "The catalog is temporarily unavailable. Try again shortly.",
    };
    throw new ApiError(
      response.status,
      problem.code,
      messages[response.status] || "The request failed. Try again.",
    );
  }
  const body = await response.text();
  return body ? (JSON.parse(body) as T) : (undefined as T);
}

export function write(
  method: string,
  session: Session,
  body?: unknown,
  revision?: number,
): RequestInit {
  const headers: Record<string, string> = { "X-CSRF-Token": session.csrf };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (revision !== undefined) headers["If-Match"] = '"' + revision + '"';
  return {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  };
}

export const statuses: Record<Status, string> = {
  planned: "Planned",
  in_progress: "In progress",
  completed: "Completed",
  paused: "Paused",
  dropped: "Dropped",
};

export const kinds: Record<string, string> = {
  movie: "Movie",
  series: "Series",
  book: "Book",
  game: "Game",
};
const fixtureCovers = [
  "low-tide-2014",
  "low-tide-2023",
  "low-tide-series",
  "paper-loomhouse",
  "loomkeepers-crossing",
];
export function cover(id?: string) {
  const prefix = "a0aa0000-0000-4000-8000-00000000000";
  if (!id?.startsWith(prefix)) return;
  const name = fixtureCovers[Number(id.slice(prefix.length)) - 1];
  return name && "/covers/" + name + ".jpg";
}
