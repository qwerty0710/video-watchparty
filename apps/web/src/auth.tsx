import {
  createContext,
  useContext,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import { ArrowRight, Mail, ShieldCheck } from "lucide-react";
import { api, errorText } from "./api";
import type { Account } from "./domain";
import { Button, ErrorNote, Field } from "./ui";
const AuthContext = createContext<{
  account: Account | null;
  loading: boolean;
  refresh: () => void;
}>({ account: null, loading: true, refresh: () => {} });
export function AuthProvider({ children }: { children: ReactNode }) {
  const client = useQueryClient();
  const q = useQuery({
    queryKey: ["me"],
    refetchOnWindowFocus: "always",
    queryFn: async () => {
      const r = await api<Account | { account: Account }>("/me");
      return "account" in r ? r.account : r;
    },
    retry: false,
  });
  return (
    <AuthContext.Provider
      value={{
        account: q.data || null,
        loading: q.isPending,
        refresh: () => void client.invalidateQueries({ queryKey: ["me"] }),
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}
export const useAuth = () => useContext(AuthContext);
export function SignIn() {
  const [email, setEmail] = useState("");
  const [challenge, setChallenge] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { refresh } = useAuth();
  const navigate = useNavigate();
  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (!challenge) {
        const r = await api<{ challengeId: string }>("/auth/email/start", {
          email,
          invitationToken:
            sessionStorage.getItem("pending-invite") || undefined,
        });
        setChallenge(r.challengeId);
      } else {
        await api("/auth/email/verify", { challengeId: challenge, code });
        refresh();
        navigate(sessionStorage.getItem("pending-invite") ? "/invite" : "/");
      }
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="auth-layout">
      <section className="auth-story">
        <PillIcon />
        <p className="eyebrow">GOOD COMPANY. GREAT TIMING.</p>
        <h1>
          Your people.
          <br />
          One shared
          <br />
          <span className="gradient-text">play button.</span>
        </h1>
        <p>
          Invite your inner circle. Settle into a movie or catch the live moment
          together, wherever you are.
        </p>
        <div className="avatar-stack">
          <span>A</span>
          <span>M</span>
          <span>R</span>
          <small>Private rooms. Shared moments.</small>
        </div>
      </section>
      <section className="panel auth-card">
        <span className="icon-box">
          <Mail size={25} />
        </span>
        <h2>{challenge ? "Check your inbox" : "Come on in"}</h2>
        <p>
          {challenge
            ? "Enter the verification code delivered to your local Mailpit inbox."
            : "Sign in with a verified email to create or join a private watch party."}
        </p>
        <form onSubmit={submit}>
          {challenge ? (
            <Field
              label="Verification code"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              autoComplete="one-time-code"
              inputMode="numeric"
              required
              autoFocus
            />
          ) : (
            <Field
              label="Email address"
              type="email"
              placeholder="you@example.test"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              autoComplete="email"
              required
            />
          )}
          <ErrorNote>{error}</ErrorNote>
          <Button disabled={busy} className="w-full">
            {busy
              ? "Please wait…"
              : challenge
                ? "Verify & continue"
                : "Send verification code"}
            <ArrowRight size={17} />
          </Button>
        </form>
        {challenge && (
          <Button
            variant="ghost"
            onClick={() => {
              setChallenge("");
              setCode("");
            }}
          >
            Use another email
          </Button>
        )}
        <div className="auth-foot">
          <ShieldCheck size={16} />
          <span>Private by invitation. Your email stays private.</span>
        </div>
        <a
          href="http://localhost:8025"
          target="_blank"
          rel="noreferrer"
          className="subtle-link"
        >
          Open local Mailpit inbox ↗
        </a>
      </section>
    </main>
  );
}
function PillIcon() {
  return <div className="mini-play">▶</div>;
}
export function Invite() {
  const { account, loading } = useAuth();
  const navigate = useNavigate();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const token = sessionStorage.getItem("pending-invite");
  async function redeem() {
    setBusy(true);
    try {
      const r = await api<{ partyId: string }>("/invitations/redeem", {
        token,
      });
      sessionStorage.removeItem("pending-invite");
      navigate("/party/" + r.partyId, { replace: true });
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="narrow panel">
      <span className="icon-box">
        <ShieldCheck />
      </span>
      <h1>A seat with your circle</h1>
      <p>
        Private invitations are bound to the invited email address. Verify your
        email before opening the room.
      </p>
      <ErrorNote>{error}</ErrorNote>
      {loading ? (
        <p>Checking your session…</p>
      ) : !account ? (
        <Button asChild>
          <Link to="/signin">
            Verify your email <ArrowRight size={16} />
          </Link>
        </Button>
      ) : token ? (
        <Button onClick={redeem} disabled={busy}>
          {busy ? "Opening…" : "Open invitation"}
        </Button>
      ) : (
        <p>
          No pending invitation. Open the private link from your invitation
          email.
        </p>
      )}
    </main>
  );
}
