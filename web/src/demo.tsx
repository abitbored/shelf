import { useQuery } from "@tanstack/react-query";
import { Link, useSearchParams } from "react-router-dom";
import { api, kinds, statuses } from "./api";
import type { Entry } from "./api";
import { Message, Poster, progressText } from "./library";

export function Demo() {
  const [params, setParams] = useSearchParams();
  const kind = params.get("kind") || "",
    id = params.get("title"),
    q = params.get("q") || "";
  const query = useQuery({
    queryKey: ["demo"],
    queryFn: () => api<{ entries: Entry[] }>("/demo"),
  });
  function choose(key: string, value: string) {
    const next = new URLSearchParams(params);
    if (value) next.set(key, value);
    else next.delete(key);
    setParams(next, { replace: key === "q" });
  }
  if (query.isPending) return <p role="status">Loading the demo shelf…</p>;
  if (query.isError) return <Message error={query.error} />;
  const selected = query.data.entries.find((e) => e.mediaId === id);
  if (selected)
    return (
      <>
        <Link to="/demo">Demo library</Link>
        <div className="detail demo-detail">
          <Poster id={id!} />
          <div>
            <p className="meta">
              {kinds[selected.kind]} · {selected.year}
            </p>
            <h1>{selected.title}</h1>
            <p>{selected.creator}</p>
            <h2>Tracking</h2>
            <p>
              {statuses[selected.status]} ·{" "}
              {progressText(selected) || "Status only"}
            </p>
            {selected.rating != null && <p>{selected.rating / 2} stars</p>}
          </div>
        </div>
      </>
    );
  const entries = query.data.entries.filter(
    (e) =>
      (!kind || kind === e.kind) &&
      e.title.toLowerCase().includes(q.trim().toLowerCase()),
  );
  return (
    <>
      <div className="section-title">
        <div>
          <p className="meta">Read-only demo</p>
          <h1>Demo library</h1>
        </div>
        <a className="button primary" href="/auth/login">
          Start your shelf
        </a>
      </div>
      <p>Browse a sample library of fictional titles.</p>
      <label className="searchbox">
        <span aria-hidden="true">⌕</span>
        <input
          type="search"
          aria-label="Search demo titles"
          placeholder="Search this library"
          value={q}
          onChange={(e) => choose("q", e.target.value)}
        />
      </label>
      <div className="tabs" aria-label="Filter demo titles">
        {[["", "All media"], ...Object.entries(kinds)].map(([key, label]) => (
          <button
            key={key}
            aria-pressed={key === kind}
            onClick={() => choose("kind", key)}
          >
            {label}
          </button>
        ))}
      </div>
      <p role="status" className="meta">
        {entries.length} {entries.length === 1 ? "title" : "titles"}
      </p>
      <div className="grid">
        {entries.map((e) => (
          <article className="card" key={e.mediaId}>
            <Poster id={e.mediaId} />
            <div className="meta">
              {kinds[e.kind]} · {e.year}
            </div>
            <h2>
              <Link to={"/demo?title=" + e.mediaId}>{e.title}</Link>
            </h2>
            <p>{e.creator}</p>
            <p className="badge">{statuses[e.status]}</p>
            <p>{progressText(e)}</p>
          </article>
        ))}
      </div>
      {!entries.length && <p>No matching titles.</p>}
    </>
  );
}

export function Credits() {
  return (
    <>
      <h1>Credits</h1>
      <section className="panel">
        <h2>Demo catalog</h2>
        <p>
          Shelf’s fictional titles and original generated cover illustrations
          were created for this project.
        </p>
      </section>
      <section className="panel">
        <h2>Catalog sources</h2>
        <p>
          Live source availability depends on the deployment’s provider
          settings.
        </p>
        <ul>
          <li>
            <a href="https://www.themoviedb.org/">TMDB</a> · Movies and series.
            This product uses the TMDB API but is not endorsed or certified by
            TMDB.
          </li>
          <li>
            <a href="https://openlibrary.org/">Open Library</a> · Books
          </li>
          <li>
            <a href="https://www.igdb.com/">IGDB</a> · Games
          </li>
        </ul>
      </section>
    </>
  );
}
