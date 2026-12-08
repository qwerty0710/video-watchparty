import { createRoot } from "react-dom/client";
import { lazy, Suspense } from "react";
import {
  BrowserRouter,
  Link,
  Route,
  Routes,
  useNavigate,
} from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Crown, LogOut, SlidersHorizontal } from "lucide-react";
import { AuthProvider, Invite, SignIn, useAuth } from "./auth";
import { Home } from "./home";
const Party = lazy(() => import("./party").then((m) => ({ default: m.Party })));
const Operator = lazy(() =>
  import("./operator").then((m) => ({ default: m.Operator })),
);
import { api } from "./api";
import { Button, Pill } from "./ui";
import "./styles.css";
const invitationMatch = location.pathname.match(/^\/invite\/([^/]+)$/);
if (invitationMatch) {
  sessionStorage.setItem(
    "pending-invite",
    decodeURIComponent(invitationMatch[1]),
  );
  history.replaceState(null, "", "/invite");
}
const client = new QueryClient({
  defaultOptions: {
    queries: { retry: 1, staleTime: 10000, refetchOnWindowFocus: true },
  },
});
function App() {
  const { account, loading, refresh } = useAuth();
  const navigate = useNavigate();
  return (
    <>
      <header className="topbar">
        <Link className="brand" to="/">
          <span className="brand-mark">▶</span>
          <span>
            watch<span className="brand-light">party</span>
            <small>TOGETHER, IN SYNC</small>
          </span>
        </Link>
        <nav>
          <Link className="nav-link" to="/">
            Discover
          </Link>
          <Link className="nav-link" to="/operator">
            <SlidersHorizontal size={15} />
            Operator
          </Link>
        </nav>
        <div className="topbar-right">
          <Pill>SANDBOX</Pill>
          {account ? (
            <>
              <span className="account-name">
                {account.premium && <Crown size={14} />}{" "}
                {account.displayName || account.email.split("@")[0]}
              </span>
              <Button
                variant="ghost"
                aria-label="Sign out"
                onClick={async () => {
                  await api("/auth/logout", {});
                  client.clear();
                  refresh();
                  navigate("/signin");
                }}
              >
                <LogOut size={17} />
              </Button>
            </>
          ) : (
            !loading && (
              <Button variant="secondary" asChild>
                <Link to="/signin">Sign in</Link>
              </Button>
            )
          )}
        </div>
      </header>
      <Suspense
        fallback={
          <main className="narrow panel">
            <p>Opening your shared screen…</p>
          </main>
        }
      >
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/signin" element={<SignIn />} />
          <Route path="/invite" element={<Invite />} />
          <Route path="/party/:id" element={<Party />} />
          <Route path="/operator" element={<Operator />} />
          <Route
            path="*"
            element={
              <main className="narrow panel">
                <h1>That page wandered off</h1>
                <Button asChild>
                  <Link to="/">Back to your circle</Link>
                </Button>
              </main>
            }
          />
        </Routes>
      </Suspense>
      <footer className="site-footer">
        <span>
          watchparty <small>Make room for your people.</small>
        </span>
        <span>
          Original sample media · Sandbox purchases · Private by invitation
        </span>
      </footer>
    </>
  );
}
createRoot(document.getElementById("root")!).render(
  <QueryClientProvider client={client}>
    <BrowserRouter>
      <AuthProvider>
        <App />
      </AuthProvider>
    </BrowserRouter>
  </QueryClientProvider>,
);
