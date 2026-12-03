import { useEffect, useRef, useState } from 'react';
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { api, ApiError, cover, kinds, statuses, write } from './api';
import type {Entry, LibraryPage, Results, Session, Status, Suggestion} from './api';

export function Message({error}: {error: unknown}) {
  return error instanceof Error ? <p className="message" role="alert">{error.message}</p> : null;
}

export function Poster({id}: {id?: string}) {
  const src = cover(id);
  return <div className="poster">{src ? <img src={src} alt="" loading="lazy"/> : <span aria-hidden="true">S.</span>}</div>;
}

function Save({item, session}: {item: Suggestion; session: Session}) {
  const cache = useQueryClient();
  const save = useMutation({mutationFn: () => api<Entry>('/library', write('POST', session,
    item.id ? {mediaId:item.id} : {reference:item.reference,kind:item.kind})),
    onSuccess: () => cache.invalidateQueries({queryKey:['library']})});
  return <div><button disabled={save.isPending || save.isSuccess} onClick={() => save.mutate()}>{save.isSuccess ? 'Saved' : save.isPending ? 'Saving…' : 'Save'}</button><span className="sr" role="status">{save.isSuccess && item.title + ' saved'}</span><Message error={save.error}/></div>;
}

export function Search({session}: {session: Session}) {
  const [input,setInput] = useState('');
  const [q,setQuery] = useState('');
  useEffect(() => { const id = setTimeout(()=>setQuery(input.trim()), 240); return ()=>clearTimeout(id); },[input]);
  const query = useQuery({queryKey:['search',q],queryFn:()=>api<Results>('/search?q='+encodeURIComponent(q)),enabled:q.length>=2});
  return <><h1>Search</h1><label className="searchbox"><span aria-hidden="true">⌕</span><input type="search" placeholder="Search by title" aria-label="Search by title" value={input} maxLength={120} onChange={e=>setInput(e.target.value)}/></label>
  <div role="status">{q.length < 2 ? 'Enter at least two characters.' : query.isPending ? 'Searching…' : query.data?.results.length === 0 ? 'No matching titles.' : ''}</div>
  <Message error={query.error}/>{q.length>=2 && query.data?.results.map(item=><article className="result" key={JSON.stringify(item.reference)}><Poster id={item.id}/><div className="grow"><div className="meta">{kinds[item.kind]} · {item.year}</div><h2>{item.title}</h2><div>{item.creator}</div></div><Save item={item} session={session}/></article>)}</>;
}

export function Edit({entry,session,close}: {entry:Entry;session:Session;close:()=>void}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [status,setStatus] = useState(entry.status);
  const [revision,setRevision] = useState(entry.revision);
  const cache = useQueryClient();
  useEffect(()=>{const el = dialog.current; el?.showModal(); return ()=>el?.close();},[]);
  const path = '/library/' + entry.mediaId;
  const save = useMutation({mutationFn:()=>api<Entry>(path,write('PATCH',session,{status},revision)),onSuccess:async()=>{
    await cache.invalidateQueries({queryKey:['library']}); close();
  },onError:async(error)=>{
    if (error instanceof ApiError && error.status===412) {
      const latest = await api<Entry>(path); setRevision(latest.revision);
    }
  }});
  return <dialog ref={dialog} onCancel={close} aria-labelledby="edit-title"><form onSubmit={e=>{e.preventDefault(); save.mutate();}}>
  <div className="meta">Track title</div><h2 id="edit-title">{entry.title}</h2><label>Status<select value={status} onChange={e=>setStatus(e.target.value as Status)}>{Object.entries(statuses).map(([v,label])=><option value={v} key={v}>{label}</option>)}</select></label>
  <Message error={save.error}/><div className="actions"><button type="button" onClick={close}>Cancel</button><button className="primary" disabled={save.isPending}>Save changes</button></div></form></dialog>;
}

export function Library({session,home=false}: {session: Session;home?: boolean}) {
  const [editing,setEditing] = useState<Entry|null>(null);
  const query = useInfiniteQuery({queryKey:['library',home],initialPageParam:'',
    queryFn:({pageParam})=>api<LibraryPage>('/library?'+new URLSearchParams({...(home?{status:'in_progress'}:{}),...(pageParam?{cursor:pageParam}:{})})),
    getNextPageParam:page=>page.nextCursor ?? undefined});
  const entries = query.data?.pages.flatMap(page=>page.entries) ?? [];
  return <><div className="section-title"><h1>{home?'Continue':'Library'}</h1><Link className="primary button" to="/search">Add a title</Link></div>
  <Message error={query.error}/>{query.isPending && <p role="status">Loading titles…</p>}
  {query.data && !entries.length && <div className="empty"><h2>{home?'Nothing in progress yet':'Your shelf is empty'}</h2><Link to="/search">Find a title to save</Link></div>}
  <div className="grid">{entries.map(e=><article className="card" key={e.mediaId}><Poster id={e.mediaId}/><p className="meta">{kinds[e.kind]} · {e.year}</p><h2>{e.title}</h2><p>{e.creator}</p><button onClick={()=>setEditing(e)} aria-label={'Edit '+e.title}>{statuses[e.status]}</button></article>)}</div>
  {query.hasNextPage && <button disabled={query.isFetchingNextPage} onClick={()=>query.fetchNextPage()}>Load more</button>}
  {editing && <Edit entry={editing} session={session} close={()=>setEditing(null)}/>}</>;
}
