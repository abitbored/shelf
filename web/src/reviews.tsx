import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError, write } from "./api";
import type { Entry, Session } from "./api";
import { Message } from "./library";

type Review = {
  id: string;
  body: string;
  visibility: "public" | "private";
  spoiler: boolean;
  revision: number;
  moderation: string;
};
type PublicReview = {
  id: string;
  title: string;
  handle: string;
  publishedAt: string;
  spoiler: boolean;
  body?: string;
};

export function MyReview({
  entry,
  session,
}: {
  entry: Entry;
  session: Session;
}) {
  const path = "/library/" + entry.mediaId + "/review";
  const query = useQuery({
    queryKey: ["my-review", entry.mediaId],
    queryFn: async () => {
      try {
        return await api<Review>(path);
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) return null;
        throw e;
      }
    },
  });
  if (query.isPending) return <p>Loading your review…</p>;
  if (query.isError) return <Message error={query.error} />;
  return (
    <ReviewEditor
      key={entry.mediaId}
      entry={entry}
      session={session}
      review={query.data}
      reload={() => query.refetch()}
    />
  );
}

function ReviewEditor({
  entry,
  session,
  review,
  reload,
}: {
  entry: Entry;
  session: Session;
  review: Review | null;
  reload: () => Promise<unknown>;
}) {
  const [draft, setDraft] = useState(review?.body || "");
  const [visibility, setVisibility] = useState<Review["visibility"]>(
    review?.visibility || "private",
  );
  const [spoiler, setSpoiler] = useState(review?.spoiler || false);
  const [revision, setRevision] = useState(review?.revision);
  const cache = useQueryClient();
  const path = "/library/" + entry.mediaId + "/review";
  const save = useMutation({
    mutationFn: async (remove: boolean) => {
      const opts = write(
        remove ? "DELETE" : "PUT",
        session,
        remove ? undefined : { body: draft, visibility, spoiler },
        revision,
      );
      if (revision === undefined)
        (opts.headers as Record<string, string>)["If-None-Match"] = "*";
      return api<Review | undefined>(path, opts);
    },
    onSuccess: async (data, remove) => {
      setRevision(data?.revision);
      if (remove) {
        setDraft("");
        setVisibility("private");
        setSpoiler(false);
      }
      await reload();
      await cache.invalidateQueries({ queryKey: ["title", entry.mediaId] });
    },
    onError: async (e) => {
      if (e instanceof ApiError && e.status === 412) {
        const fresh = await api<Review>(path).catch((err: unknown) => {
          if (err instanceof ApiError && err.status === 404) return null;
          throw err;
        });
        setRevision(fresh?.revision);
        await reload();
      }
    },
  });
  return (
    <section className="panel">
      <h2>My review</h2>
      {review?.moderation === "hidden" && (
        <p role="status">Hidden by moderation</p>
      )}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate(false);
        }}
      >
        <label>
          Review
          <textarea
            rows={6}
            required
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
          />
        </label>
        <div className="filters">
          <label>
            Visibility
            <select
              value={visibility}
              onChange={(e) =>
                setVisibility(e.target.value as Review["visibility"])
              }
            >
              <option value="private">Private</option>
              <option value="public">Public</option>
            </select>
          </label>
          <label className="check">
            <input
              type="checkbox"
              checked={spoiler}
              onChange={(e) => setSpoiler(e.target.checked)}
            />
            Contains spoilers
          </label>
        </div>
        <p className="meta">
          {Array.from(draft.trim()).length} / 5,000 characters
        </p>
        <Message error={save.error} />
        <div className="actions">
          <button
            className="primary"
            disabled={
              save.isPending ||
              !draft.trim() ||
              Array.from(draft.trim()).length > 5000
            }
          >
            Save review
          </button>
          {review && (
            <button
              type="button"
              disabled={save.isPending}
              onClick={() => {
                if (window.confirm("Delete this review?")) save.mutate(true);
              }}
            >
              Delete review
            </button>
          )}
        </div>
        <p role="status">{save.isSuccess && "Changes saved."}</p>
        {review?.visibility === "public" && review.moderation !== "hidden" && (
          <Link to={"/reviews/" + review.id}>Open public review</Link>
        )}
      </form>
    </section>
  );
}

export function PublicReviewPage({ session }: { session?: Session | null }) {
  const { id } = useParams(),
    path = "/reviews/" + id;
  const publicReview = useQuery({
    queryKey: ["public-review", id],
    queryFn: () => api<PublicReview>(path),
    gcTime: 0,
  });
  const [reason, setReason] = useState("");
  const body = useMutation({
    mutationFn: () => api<{ body: string }>(path + "/body"),
  });
  const report = useMutation({
    mutationFn: () =>
      api(path + "/reports", write("POST", session!, { reason })),
  });
  if (publicReview.isPending) return <p>Loading review…</p>;
  if (publicReview.isError || !publicReview.data) return <Message error={publicReview.error} />;
  const r = publicReview.data;
  return (
    <>
      <p className="meta">Public review</p>
      <h1>{r.title}</h1>
      <p>
        By {r.handle} · {new Date(r.publishedAt).toLocaleDateString()}
      </p>
      {r.spoiler && !body.data ? (
        <button disabled={body.isPending} onClick={() => body.mutate()}>
          Reveal spoiler
        </button>
      ) : (
        <p className="review-body">{r.spoiler ? body.data?.body : r.body}</p>
      )}
      <Message error={body.error} />
      <div className="panel">
        <h2>Report review</h2>
        {session ? (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              report.mutate();
            }}
          >
            <label>
              Reason
              <input
                required
                maxLength={500}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            <button
              disabled={!reason.trim() || report.isPending || report.isSuccess}
            >
              Submit report
            </button>
            <p role="status">{report.isSuccess && "Report submitted."}</p>
            <Message error={report.error} />
          </form>
        ) : (
          <a href="/auth/login">Sign in to report</a>
        )}
      </div>
    </>
  );
}

export function RemoveEntry({
  entry,
  session,
}: {
  entry: Entry;
  session: Session;
}) {
  const navigate = useNavigate(),
    cache = useQueryClient();
  const remove = useMutation({
    mutationFn: () =>
      api(
        "/library/" + entry.mediaId,
        write("DELETE", session, undefined, entry.revision),
      ),
    onSuccess: async () => {
      cache.removeQueries({ queryKey: ["entry", entry.mediaId] });
      await cache.invalidateQueries({ queryKey: ["library"] });
      navigate("/library");
    },
    onError: async (e) => {
      if (e instanceof ApiError && e.status === 412)
        await cache.invalidateQueries({ queryKey: ["entry", entry.mediaId] });
    },
  });
  return (
    <div className="panel">
      <button
        disabled={remove.isPending}
        onClick={() => {
          if (
            window.confirm(
              "Remove this title, its rating, and its review from your library?",
            )
          )
            remove.mutate();
        }}
      >
        Remove from library
      </button>
      <Message error={remove.error} />
    </div>
  );
}

export function Settings({ session }: { session: Session }) {
  const [handle, setHandle] = useState(session.handle);
  const cache = useQueryClient();
  const rename = useMutation({
    mutationFn: () => api("/me", write("PATCH", session, { handle })),
    onSuccess: () => cache.invalidateQueries({ queryKey: ["me"] }),
  });
  const del = useMutation({
    mutationFn: () => api("/me", write("DELETE", session, { confirm: true })),
    onSuccess: () => {
      cache.clear();
      window.location.assign("/");
    },
  });
  return (
    <>
      <h1>Settings</h1>
      <section className="panel">
        <h2>Profile</h2>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            rename.mutate();
          }}
        >
          <label>
            Display handle
            <input
              required
              value={handle}
              onChange={(e) => setHandle(e.target.value)}
            />
          </label>
          <button disabled={rename.isPending}>Save handle</button>
          <Message error={rename.error} />
          <p role="status">{rename.isSuccess && "Handle saved."}</p>
        </form>
      </section>
      <section className="panel">
        <h2>Your data</h2>
        <a
          className="button"
          href="/api/v1/me/export"
          download="shelf-export.json"
        >
          Download JSON export
        </a>{" "}
        <Link className="button" to="/import">
          Import library
        </Link>
      </section>
      <section className="panel">
        <h2>Delete account</h2>
        <p>
          Deleting your account removes your library, reviews, and sessions.
        </p>
        <button
          onClick={() => {
            if (
              window.confirm(
                "Permanently delete your Shelf account and all its records?",
              )
            )
              del.mutate();
          }}
        >
          Delete my account
        </button>
        <Message error={del.error} />
        {del.isError && (
          <p>
            <a href="/auth/login">Sign in again to confirm your identity</a>
          </p>
        )}
      </section>
    </>
  );
}
