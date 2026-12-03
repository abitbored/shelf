import { useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { api, ApiError, kinds, write } from "./api";
import type { LibraryPage, Session } from "./api";
import { Message } from "./library";

type ListItem = { mediaId: string; title: string; kind: string };
type Collection = {
  id: string;
  name: string;
  revision: number;
  items: ListItem[];
};

export function Lists({ session }: { session: Session }) {
  const cache = useQueryClient();
  const query = useQuery({
    queryKey: ["lists"],
    queryFn: () => api<{ lists: Collection[] }>("/lists"),
  });
  const [name, setName] = useState("");
  const [selected, setSelected] = useState("");
  const create = useMutation({
    mutationFn: () =>
      api<Collection>("/lists", write("POST", session, { name: name.trim() })),
    onSuccess: async (list) => {
      await cache.invalidateQueries({ queryKey: ["lists"] });
      setName("");
      setSelected(list.id);
    },
  });
  const current = query.data?.lists.find((l) => l.id === selected);
  return (
    <>
      <h1>Private lists</h1>
      <form
        className="actions"
        onSubmit={(e) => {
          e.preventDefault();
          create.mutate();
        }}
      >
        <label>
          New list name
          <input
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <button className="primary" disabled={!name.trim() || create.isPending}>
          Create list
        </button>
      </form>
      <Message error={create.error} />
      <Message error={query.error} />
      <div className="tabs">
        {query.data?.lists.map((l) => (
          <button
            key={l.id}
            aria-pressed={l.id === selected}
            onClick={() => setSelected(l.id)}
          >
            {l.name} ({l.items.length})
          </button>
        ))}
      </div>
      {current && (
        <ListEditor
          key={current.id}
          list={current}
          session={session}
          close={() => setSelected("")}
        />
      )}
    </>
  );
}

function ListEditor({
  list,
  session,
  close,
}: {
  list: Collection;
  session: Session;
  close: () => void;
}) {
  const cache = useQueryClient();
  const [name, setName] = useState(list.name),
    [ids, setIds] = useState(list.items.map((i) => i.mediaId)),
    [revision, setRevision] = useState(list.revision);
  const library = useInfiniteQuery({
    queryKey: ["library", "list-editor"],
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      api<LibraryPage>(
        "/library?" +
          new URLSearchParams(pageParam ? { cursor: pageParam } : {}),
      ),
    getNextPageParam: (p) => p.nextCursor ?? undefined,
  });
  const catalog = new Map<string, ListItem>(
    list.items.map((i) => [i.mediaId, i]),
  );
  library.data?.pages.forEach((p) =>
    p.entries.forEach((e) => catalog.set(e.mediaId, e)),
  );
  const mutate = useMutation({
    mutationFn: (remove: boolean) =>
      api<Collection | undefined>(
        "/lists/" + list.id,
        write(
          remove ? "DELETE" : "PUT",
          session,
          remove ? undefined : { name: name.trim(), mediaIds: ids },
          revision,
        ),
      ),
    onSuccess: async (result, remove) => {
      if (remove) close();
      else if (result) setRevision(result.revision);
      await cache.invalidateQueries({ queryKey: ["lists"] });
    },
    onError: async (e) => {
      if (e instanceof ApiError && e.status === 412) {
        const fresh = await api<{ lists: Collection[] }>("/lists");
        const updated = fresh.lists.find((l) => l.id === list.id);
        if (updated) setRevision(updated.revision);
        await cache.invalidateQueries({ queryKey: ["lists"] });
      }
    },
  });
  function move(index: number, to: number) {
    const copy = [...ids];
    [copy[index], copy[to]] = [copy[to], copy[index]];
    setIds(copy);
  }
  return (
    <section className="panel">
      <h2>Edit list</h2>
      <label>
        List name
        <input value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <h3>Titles in order</h3>
      {!ids.length && <p>No titles added yet.</p>}
      <ol className="ordered">
        {ids.map((id, index) => (
          <li key={id}>
            <Link to={"/titles/" + id}>
              {catalog.get(id)?.title || "Metadata unavailable"}
            </Link>
            <div className="actions">
              <button
                disabled={index === 0}
                onClick={() => move(index, index - 1)}
              >
                Move up
              </button>
              <button
                disabled={index === ids.length - 1}
                onClick={() => move(index, index + 1)}
              >
                Move down
              </button>
              <button onClick={() => setIds(ids.filter((v) => v !== id))}>
                Remove
              </button>
            </div>
          </li>
        ))}
      </ol>
      <h3>Add from your library</h3>
      <Message error={library.error} />
      <div className="tabs">
        {Array.from(catalog.values())
          .filter((e) => !ids.includes(e.mediaId))
          .map((e) => (
            <button key={e.mediaId} onClick={() => setIds([...ids, e.mediaId])}>
              {e.title} · {kinds[e.kind]}
            </button>
          ))}
      </div>
      {library.hasNextPage && (
        <button onClick={() => library.fetchNextPage()}>
          Load more titles
        </button>
      )}
      <Message error={mutate.error} />
      <div className="actions">
        <button
          className="primary"
          disabled={!name.trim() || mutate.isPending}
          onClick={() => mutate.mutate(false)}
        >
          Save list
        </button>
        <button
          disabled={mutate.isPending}
          onClick={() => {
            if (
              window.confirm(
                "Delete this list? Your library entries will be kept.",
              )
            )
              mutate.mutate(true);
          }}
        >
          Delete list
        </button>
      </div>
      <p role="status">{mutate.isSuccess && "List saved."}</p>
    </section>
  );
}

type ImportFile = {
  version: 1;
  entries: Array<{ mediaId?: string; title?: string; kind: string }>;
};
type Row = {
  index: number;
  state: "matched" | "ambiguous" | "missing" | "existing";
  candidates: Array<ListItem & { year?: number; creator?: string }>;
};
export function ImportLibrary({ session }: { session: Session }) {
  const cache = useQueryClient();
  const [file, setFile] = useState<File | null>(null),
    [data, setData] = useState<ImportFile | null>(null);
  const [choices, setChoices] = useState<Record<string, string>>({});
  const preview = useMutation({
    mutationFn: async () => {
      if (!file || file.size > 1024 * 1024)
        throw new Error("Choose a Shelf JSON file up to 1 MiB.");
      let parsed: ImportFile;
      try {
        parsed = JSON.parse(await file.text());
      } catch {
        throw new Error("This file contains invalid JSON.");
      }
      if (!parsed || parsed.version !== 1 || !Array.isArray(parsed.entries))
        throw new Error("Choose a version 1 Shelf export.");
      if (parsed.entries.length > 500)
        throw new Error("Choose up to 500 entries per import.");
      const envelope = { version: 1 as const, entries: parsed.entries };
      const response = await api<{ rows: Row[] }>(
        "/import/preview",
        write("POST", session, envelope),
      );
      setData(envelope);
      setChoices({});
      return response;
    },
  });
  const commit = useMutation({
    mutationFn: () =>
      api<{ added: number; skipped: number }>(
        "/import",
        write("POST", session, { ...data, choices }),
      ),
    onSuccess: () => cache.invalidateQueries({ queryKey: ["library"] }),
  });
  const unresolved = preview.data?.rows.some(
    (r) => r.state === "ambiguous" && !choices[r.index],
  );
  return (
    <>
      <h1>Import library</h1>
      <p>
        Preview a version 1 Shelf JSON export. Import up to 500 entries per
        file. Existing entries keep their tracking, ratings, and reviews.
        Imported reviews start private.
      </p>
      <label>
        Shelf JSON file
        <input
          type="file"
          accept="application/json,.json"
          disabled={preview.isPending || commit.isPending}
          onChange={(e) => {
            setFile(e.target.files?.[0] || null);
            setData(null);
            preview.reset();
            commit.reset();
          }}
        />
      </label>
      <button
        disabled={!file || preview.isPending || commit.isPending}
        onClick={() => {
          commit.reset();
          preview.mutate();
        }}
      >
        Preview import
      </button>
      <Message error={preview.error} />
      {preview.data && data && (
        <section className="panel">
          <h2>Preview</h2>
          <ol className="ordered">
            {preview.data.rows.map((r) => (
              <li key={r.index}>
                <strong>
                  {data.entries[r.index]?.title ||
                    r.candidates[0]?.title ||
                    data.entries[r.index]?.mediaId ||
                    "Unknown title"}
                </strong>
                <p>
                  {
                    {
                      matched: "Ready to add",
                      ambiguous: "Choose a matching title",
                      missing: "No match · skipped",
                      existing: "Already in your library · skipped",
                    }[r.state]
                  }
                </p>
                {r.state === "ambiguous" && (
                  <label>
                    Match for row {r.index + 1}
                    <select
                      value={choices[r.index] || ""}
                      onChange={(e) =>
                        setChoices({ ...choices, [r.index]: e.target.value })
                      }
                    >
                      <option value="">Choose a match</option>
                      {r.candidates.map((c) => (
                        <option key={c.mediaId} value={c.mediaId}>
                          {c.title} · {kinds[c.kind]} · {c.year} {c.creator}
                        </option>
                      ))}
                      <option value="skip">Skip this row</option>
                    </select>
                  </label>
                )}
              </li>
            ))}
          </ol>
          <button
            className="primary"
            disabled={unresolved || commit.isPending || commit.isSuccess}
            onClick={() => commit.mutate()}
          >
            Confirm import
          </button>
          <Message error={commit.error} />
          <p role="status">
            {commit.data &&
              commit.data.added +
                " added, " +
                commit.data.skipped +
                " skipped."}
          </p>
        </section>
      )}
    </>
  );
}
