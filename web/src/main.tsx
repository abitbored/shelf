import { ImportLibrary, Lists } from "./collections";
import { Demo, Credits } from "./demo";
import { createRoot } from "react-dom/client";
import {
  BrowserRouter,
  Link,
  NavLink,
  Route,
  Routes,
  useLocation,
} from "react-router-dom";
import {
  QueryClient,
  QueryClientProvider,
  useMutation,
  useQuery,
} from "@tanstack/react-query";
import { api, ApiError, write } from "./api";
import type { Session } from "./api";
import { Library, Message, Search, TitlePage } from "./library";
import { PublicReviewPage, Settings } from "./reviews";
import "./style.css";

const client = new QueryClient({
  defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
});

function Welcome() {
  return (
    <div className="welcome">
      <div className="intro">
        <p className="meta">PERSONAL MEDIA LIBRARY</p>
        <h1>Your shelf.</h1>
        <p>
          Keep the movies, series, books, and games you want to return to in one
          place.
        </p>
        <div className="actions">
          <Link className="button primary" to="/demo">
            Explore demo
          </Link>
          <a className="button" href="/auth/login">
            Sign in
          </a>
        </div>
      </div>
      <div className="stack" aria-hidden="true">
        <img src="/covers/low-tide-2023.jpg" alt="" />
        <img src="/covers/paper-loomhouse.jpg" alt="" />
        <img src="/covers/loomkeepers-crossing.jpg" alt="" />
      </div>
    </div>
  );
}

function App() {
  const { pathname } = useLocation();
  const me = useQuery({
    queryKey: ["me"],
    queryFn: async () => {
      try {
        return await api<Session>("/me");
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) return null;
        throw e;
      }
    },
  });
  const session = me.data;
  const logout = useMutation({
    mutationFn: () => api("/auth/logout", write("POST", session!)),
    onSuccess: () => {
      client.clear();
      window.location.assign("/");
    },
  });
  const guarded = (screen: React.ReactNode) =>
    session ? (
      screen
    ) : me.isPending ? (
      <p>Loading your shelf…</p>
    ) : me.isError ? (
      <Message error={me.error} />
    ) : (
      <Welcome />
    );
  return (
    <>
      <a className="skip" href="#main">
        Skip to content
      </a>
      <header>
        <div className="top">
          <Link className="brand" to="/">
            <span aria-hidden="true" className="books">
              <i />
              <i />
              <i />
            </span>
            Shelf
          </Link>
          {session && (
            <nav aria-label="Main">
              <NavLink end to="/">
                Continue
              </NavLink>
              <NavLink to="/library">Library</NavLink>
              <NavLink to="/search">Search</NavLink>
              <NavLink to="/lists">Lists</NavLink>
              <NavLink to="/settings">Settings</NavLink>
            </nav>
          )}
          <div className="account">
            {session ? (
              <button onClick={() => logout.mutate()}>Sign out</button>
            ) : (
              <a href="/auth/login">Sign in</a>
            )}
          </div>
        </div>
      </header>
      <main id="main">
        <Message error={logout.error} />
        <Routes>
          <Route
            path="/"
            element={guarded(session && <Library session={session} home />)}
          />
          <Route
            path="/library"
            element={guarded(session && <Library session={session} />)}
          />
          <Route
            path="/search"
            element={guarded(session && <Search session={session} />)}
          />
          <Route
            path="/lists"
            element={guarded(session && <Lists session={session} />)}
          />
          <Route
            path="/import"
            element={guarded(session && <ImportLibrary session={session} />)}
          />
          <Route path="/demo" element={<Demo />} />
          <Route path="/credits" element={<Credits />} />
          <Route
            path="/settings"
            element={guarded(session && <Settings session={session} />)}
          />
          <Route
            path="/reviews/:id"
            element={<PublicReviewPage key={pathname} session={session} />}
          />
          <Route
            path="/titles/:id"
            element={<TitlePage key={pathname} session={session} />}
          />
          <Route
            path="*"
            element={
              <>
                <h1>Page unavailable</h1>
                <Link to="/">Return to Shelf</Link>
              </>
            }
          />
        </Routes>
      </main>
      <footer>
        <Link className="brand" to="/">
          Shelf
        </Link>
        <Link to="/credits">Credits</Link>
      </footer>
    </>
  );
}
createRoot(document.getElementById("root")!).render(
  <QueryClientProvider client={client}>
    <BrowserRouter>
      <App />
    </BrowserRouter>
  </QueryClientProvider>,
);
