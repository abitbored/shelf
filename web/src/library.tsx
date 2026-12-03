import { MyReview, RemoveEntry } from "./reviews";
import { useEffect, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { api, ApiError, cover, kinds, statuses, write } from "./api";
import type {
  Entry,
  LibraryPage,
  Progress,
  Results,
  Session,
  Status,
  Suggestion,
} from "./api";

export function Message({ error }: { error: unknown }) {
  return error instanceof Error ? (
    <p className="message" role="alert">
      {error.message}
    </p>
  ) : null;
}

export function Poster({ id }: { id?: string }) {
  const src = cover(id);
  return (
    <div className="poster">
      {src ? (
        <img src={src} alt="" loading="lazy" />
      ) : (
        <span aria-hidden="true">S.</span>
      )}
    </div>
  );
}

function Save({ item, session }: { item: Suggestion; session: Session }) {
  const cache = useQueryClient();
  const save = useMutation({
    mutationFn: () =>
      api<Entry>(
        "/library",
        write(
          "POST",
          session,
          item.id
            ? { mediaId: item.id }
            : { reference: item.reference, kind: item.kind },
        ),
      ),
    onSuccess: () => cache.invalidateQueries({ queryKey: ["library"] }),
  });
  return (
    <div>
      <button
        disabled={save.isPending || save.isSuccess}
        onClick={() => save.mutate()}
      >
        {save.isSuccess ? "Saved" : save.isPending ? "Saving…" : "Save"}
      </button>
      <span className="sr" role="status">
        {save.isSuccess && item.title + " saved"}
      </span>
      <Message error={save.error} />
    </div>
  );
}

export function progressText(entry: Entry) {
  if (entry.kind === "series" && entry.season != null && entry.episode != null)
    return "S" + entry.season + " · E" + entry.episode;
  if (entry.kind === "book" && entry.percent != null)
    return entry.percent + "% read";
  if (entry.kind === "game" && entry.minutes != null)
    return (
      Math.floor(entry.minutes / 60) + "h " + (entry.minutes % 60) + "m played"
    );
  return "";
}

export function Search({ session }: { session: Session }) {
  const [input, setInput] = useState("");
  const [q, setQuery] = useState("");
  useEffect(() => {
    const id = setTimeout(() => setQuery(input.trim()), 240);
    return () => clearTimeout(id);
  }, [input]);
  const [params, setParams] = useSearchParams();
  const kind = params.get("kind") || "";
  const query = useQuery({
    queryKey: ["search", q, kind],
    queryFn: () =>
      api<Results>(
        "/search?" + new URLSearchParams({ q, ...(kind ? { kind } : {}) }),
      ),
    enabled: q.length >= 2,
  });
  return (
    <>
      <h1>Search</h1>
      <label className="searchbox">
        <span aria-hidden="true">⌕</span>
        <input
          type="search"
          placeholder="Search by title"
          aria-label="Search by title"
          value={input}
          maxLength={120}
          onChange={(e) => setInput(e.target.value)}
        />
      </label>
      <label className="filter">
        Media type
        <select
          value={kind}
          onChange={(e) =>
            setParams(e.target.value ? { kind: e.target.value } : {})
          }
        >
          <option value="">All media</option>
          {Object.entries(kinds).map(([v, label]) => (
            <option value={v} key={v}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <div role="status">
        {q.length < 2
          ? "Enter at least two characters."
          : query.isPending
            ? "Searching…"
            : query.data?.results.length === 0
              ? "No matching titles."
              : ""}
        {query.data?.sources
          .filter((s) => s.outcome === "unavailable")
          .map((s) => (
            <p key={s.provider}>
              {s.provider} is unavailable. Other results are shown.
            </p>
          ))}
      </div>
      <Message error={query.error} />
      {q.length >= 2 &&
        query.data?.results.map((item) => (
          <article className="result" key={JSON.stringify(item.reference)}>
            <Poster id={item.id} />
            <div className="grow">
              <div className="meta">
                {kinds[item.kind]} · {item.year}
              </div>
              <h2>{item.title}</h2>
              <div>{item.creator}</div>
            </div>
            <Save item={item} session={session} />
          </article>
        ))}
    </>
  );
}

export function Edit({
  entry: initialEntry,
  session,
  close,
}: {
  entry: Entry;
  session: Session;
  close: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [entry, setEntry] = useState(initialEntry);
  const [status, setStatus] = useState<Status>();
  const fields: Array<[keyof Progress, string, number, number?]> =
    entry.kind === "series"
      ? [
          ["season", "Last season", 0],
          ["episode", "Last episode", 1],
        ]
      : entry.kind === "book"
        ? [["percent", "Percent read", 0, 100]]
        : entry.kind === "game"
          ? [["minutes", "Minutes played", 0]]
          : [];
  const [progress, setProgress] = useState<Progress>({});
  const cache = useQueryClient();
  useEffect(() => {
    const el = dialog.current;
    el?.showModal();
    return () => el?.close();
  }, []);
  const path = "/library/" + entry.mediaId;
  const save = useMutation({
    mutationFn: () => {
      const changes = { ...progress, status: status ?? entry.status };
      if ("season" in progress || "episode" in progress) {
        changes.season = "season" in progress ? progress.season : entry.season;
        changes.episode = "episode" in progress ? progress.episode : entry.episode;
      }
      return api<Entry>(path, write("PATCH", session, changes, entry.revision));
    },
    onSuccess: async (updated) => {
      cache.setQueryData(["entry", entry.mediaId], updated);
      await cache.invalidateQueries({ queryKey: ["library"] });
      close();
    },
    onError: async (error) => {
      if (error instanceof ApiError && error.status === 412) {
        const latest = await api<Entry>(path);
        setEntry(latest);
      }
    },
  });
  return (
    <dialog ref={dialog} onCancel={close} aria-labelledby="edit-title">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <div className="meta">Track title</div>
        <h2 id="edit-title">{entry.title}</h2>
        <label>
          Status
          <select
            value={status ?? entry.status}
            onChange={(e) => setStatus(e.target.value as Status)}
          >
            {Object.entries(statuses).map(([v, label]) => (
              <option value={v} key={v}>
                {label}
              </option>
            ))}
          </select>
        </label>
        <label>
          Rating
          <select
            value={
              (progress.rating === undefined
                ? entry.rating
                : progress.rating) ?? ""
            }
            onChange={(e) =>
              setProgress({
                ...progress,
                rating: e.target.value ? Number(e.target.value) : null,
              })
            }
          >
            <option value="">Unrated (clear)</option>
            {Array.from({ length: 10 }, (_, i) => (
              <option value={i + 1} key={i}>
                {(i + 1) / 2} stars
              </option>
            ))}
          </select>
        </label>
        {fields.map(([key, label, min, max]) => (
          <label key={key}>
            {label}
            <input
              type="number"
              min={min}
              max={max}
              step={1}
              value={(key in progress ? progress[key] : entry[key]) ?? ""}
              onChange={(e) =>
                setProgress({
                  ...progress,
                  [key]: e.target.value === "" ? null : e.target.valueAsNumber,
                })
              }
            />
          </label>
        ))}
        {entry.kind === "series" && (
          <button type="button" onClick={() => setProgress({ ...progress, season: null, episode: null })}>
            Clear episode bookmark
          </button>
        )}
        <Message error={save.error} />
        <div className="actions">
          <button type="button" onClick={close}>
            Cancel
          </button>
          <button className="primary" disabled={save.isPending}>
            Save changes
          </button>
        </div>
      </form>
    </dialog>
  );
}

export function Library({
  session,
  home = false,
}: {
  session: Session;
  home?: boolean;
}) {
  const [editing, setEditing] = useState<Entry | null>(null);
  const [params, setParams] = useSearchParams();
  const filters = Object.fromEntries(
    ["kind", "status", "sort"].flatMap((key) =>
      params.get(key) ? [[key, params.get(key)!]] : [],
    ),
  );
  const list = !home && params.get("view") === "list";
  function choose(key: string, value: string) {
    const next = new URLSearchParams(params);
    if (value) next.set(key, value);
    else next.delete(key);
    setParams(next);
  }
  const query = useInfiniteQuery({
    queryKey: ["library", home, home ? null : filters],
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      api<LibraryPage>(
        "/library?" +
          new URLSearchParams({
            ...(home ? { status: "in_progress" } : filters),
            ...(pageParam ? { cursor: pageParam } : {}),
          }),
      ),
    getNextPageParam: (page) => page.nextCursor ?? undefined,
  });
  const recent = useQuery({
    queryKey: ["library", "recent-home"],
    queryFn: () => api<LibraryPage>("/library?limit=6"),
    enabled: home,
  });
  const entries = query.data?.pages.flatMap((page) => page.entries) ?? [];
  return (
    <>
      <div className="section-title">
        <h1>{home ? "Continue" : "Library"}</h1>
        <Link className="primary button" to="/search">
          Add a title
        </Link>
      </div>
      {!home && (
        <div className="filters">
          {(
            [
              ["kind", "Media type", kinds, "All media"],
              ["status", "Status", statuses, "All statuses"],
              ["sort", "Sort", { title: "Title" }, "Recently updated"],
              ["view", "View", { list: "List" }, "Grid"],
            ] as const
          ).map(([key, label, options, all]) => (
            <label className="filter" key={key}>
              {label}
              <select
                value={params.get(key) || ""}
                onChange={(e) => choose(key, e.target.value)}
              >
                <option value="">{all}</option>
                {Object.entries(options).map(([v, name]) => (
                  <option value={v} key={v}>
                    {name}
                  </option>
                ))}
              </select>
            </label>
          ))}
        </div>
      )}
      <Message error={query.error} />
      {query.isPending && <p role="status">Loading titles…</p>}
      {query.data && !entries.length && (
        <div className="empty">
          <h2>
            {home
              ? "Nothing in progress yet"
              : Object.keys(filters).length
                ? "No matching entries"
                : "Your shelf is empty"}
          </h2>
          <Link to="/search">Find a title to save</Link>
        </div>
      )}
      <div className={list ? "list" : "grid"}>
        {entries.map((e) => (
          <article className="card" key={e.mediaId}>
            <Poster id={e.mediaId} />
            <div className="grow">
              <p className="meta">
                {kinds[e.kind]} · {e.year}
              </p>
              <h2>
                <Link to={"/titles/" + e.mediaId}>{e.title}</Link>
              </h2>
              <p>{e.creator}</p>
              {progressText(e) && <p>{progressText(e)}</p>}
            </div>
            <button
              onClick={() => setEditing(e)}
              aria-label={"Edit " + e.title}
            >
              {statuses[e.status]}
            </button>
          </article>
        ))}
      </div>
      {query.hasNextPage && (
        <button
          disabled={query.isFetchingNextPage}
          onClick={() => query.fetchNextPage()}
        >
          Load more
        </button>
      )}
      {home && (
        <section className="recent">
          <h2>Recently updated</h2>
          <Message error={recent.error} />
          {recent.data?.entries.map((e) => (
            <p key={e.mediaId}>
              <Link to={"/titles/" + e.mediaId}>{e.title}</Link> ·{" "}
              {statuses[e.status]}
            </p>
          ))}
        </section>
      )}
      {editing && (
        <Edit
          entry={editing}
          session={session}
          close={() => setEditing(null)}
        />
      )}
    </>
  );
}

export type PublicSummary = { id: string; handle: string };
export function TitlePage({ session }: { session?: Session | null }) {
  const { id } = useParams();
  const item = useQuery({
    queryKey: ["title", id],
    queryFn: () =>
      api<Suggestion & { publicReviews: PublicSummary[]; sourceUrl?: string }>(
        "/titles/" + id,
      ),
  });
  const entry = useQuery({
    queryKey: ["entry", id],
    queryFn: async () => {
      try {
        return await api<Entry>("/library/" + id);
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) return null;
        throw e;
      }
    },
    enabled: !!session,
  });
  const [editing, setEditing] = useState(false);
  if (item.isPending) return <p>Loading title…</p>;
  if (!item.data) return <Message error={item.error} />;
  const t = item.data,
    e = entry.data;
  return (
    <>
      <div className="detail">
        <Poster id={id} />
        <div>
          <p className="meta">
            {kinds[t.kind]} · {t.year}
          </p>
          <h1>{t.title}</h1>
          <p>{t.creator}</p>
          {t.sourceUrl ? (
            <a href={t.sourceUrl} rel="noreferrer">
              Catalog source
            </a>
          ) : (
            <p className="meta">{t.reference?.provider || "Shelf catalog"}</p>
          )}
          {session && (
            <section>
              <h2>Track</h2>
              <Message error={entry.error} />
              {e ? (
                <>
                  <p>
                    {statuses[e.status]} {progressText(e)}
                  </p>
                  <button onClick={() => setEditing(true)}>
                    Edit tracking
                  </button>
                </>
              ) : (
                entry.isSuccess && <Save item={t} session={session} />
              )}
            </section>
          )}
        </div>
      </div>
      {editing && e && session && (
        <Edit entry={e} session={session} close={() => setEditing(false)} />
      )}
      {e && session && <MyReview entry={e} session={session} />}
      {e && session && <RemoveEntry entry={e} session={session} />}
      <section className="recent">
        <h2>Public reviews</h2>
        {t.publicReviews?.length ? (
          t.publicReviews.map((r) => (
            <p key={r.id}>
              <Link to={"/reviews/" + r.id}>Review by {r.handle}</Link>
            </p>
          ))
        ) : (
          <p>No public reviews yet.</p>
        )}
      </section>
    </>
  );
}
