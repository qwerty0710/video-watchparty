import { useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import {
  ArrowRight,
  Check,
  Clapperboard,
  Copy,
  Plus,
  Radio,
  Users,
} from "lucide-react";
import { api, errorText } from "./api";
import { useAuth } from "./auth";
import type { CatalogItem } from "./domain";
import { Button, ErrorNote, Field, Pill } from "./ui";
export function useCatalog() {
  return useQuery({
    queryKey: ["catalog"],
    queryFn: async () => {
      const r = await api<{ items: CatalogItem[] }>("/catalog");
      return r.items;
    },
  });
}
type Created = {
  partyId: string;
  expiresAt: string;
  invitations?: Array<{ invitationId: string; email: string; url: string }>;
};
export function Home() {
  const { account } = useAuth();
  const catalog = useCatalog();
  const [creating, setCreating] = useState(false);
  const [emails, setEmails] = useState("");
  const [content, setContent] = useState("sample-vod-1");
  const [created, setCreated] = useState<Created | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [roomId, setRoomId] = useState("");
  const [copied, setCopied] = useState("");
  const navigate = useNavigate();
  async function create(e: FormEvent) {
    e.preventDefault();
    const list = emails.split(/[\s,;]+/).filter(Boolean);
    if (
      list.length < 1 ||
      list.length > 99 ||
      new Set(list.map((x) => x.toLowerCase())).size !== list.length
    ) {
      setError("Enter 1–99 unique guest emails.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      setCreated(
        await api<Created>("/parties", {
          inviteeEmails: list,
          initialContentId: content,
        }),
      );
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="page">
      <div className="page-heading">
        <div>
          <p className="eyebrow">YOUR NEXT SHARED MOMENT</p>
          <h1>
            Better <span className="gradient-text">together.</span>
          </h1>
          <p>One host. Your favourite people. Perfectly in sync.</p>
        </div>
        <Pill live>Private watch parties</Pill>
      </div>
      <section className="hero-card">
        <div className="hero-content">
          <Pill>MADE FOR YOUR INNER CIRCLE</Pill>
          <h2>
            Make a night
            <br />
            of it.
          </h2>
          <p>
            Bring up to 99 friends into a private room.
            <br />
            You control the screen. Everyone shares the moment.
          </p>
          <Button
            onClick={() => (account ? setCreating(true) : navigate("/signin"))}
          >
            <Plus size={18} />
            {account ? "Create a watch party" : "Sign in to get started"}
          </Button>
          <div className="hero-facts">
            <span>
              <Users size={15} />
              Up to 100 people
            </span>
            <span>
              <Clapperboard size={15} />
              Movies & live
            </span>
          </div>
        </div>
        <div className="hero-art" aria-hidden="true">
          <div className="orbit orbit-one" />
          <div className="orbit orbit-two" />
          <div className="cinema-screen">
            <span className="screen-label">TOGETHER, IN SYNC</span>
            <div className="screen-play">▶</div>
            <div className="screen-line" />
          </div>
          <div className="floating-avatar avatar-one">A</div>
          <div className="floating-avatar avatar-two">M</div>
          <div className="floating-avatar avatar-three">R</div>
          <div className="floating-bubble">🔥 &nbsp; that moment!</div>
        </div>
      </section>
      {account && (
        <form
          className="join-strip"
          onSubmit={(e) => {
            e.preventDefault();
            navigate("/party/" + encodeURIComponent(roomId));
          }}
        >
          <div>
            <h3>Already have a room?</h3>
            <p>Open your invitation email, or enter a room ID.</p>
          </div>
          <input
            aria-label="Room ID"
            placeholder="Room ID"
            value={roomId}
            onChange={(e) => setRoomId(e.target.value)}
            required
          />
          <Button variant="secondary">
            Join room <ArrowRight size={16} />
          </Button>
        </form>
      )}
      <section className="section-heading">
        <div>
          <p className="eyebrow">ON THE SHARED SCREEN</p>
          <h2>Pick your kind of night</h2>
        </div>
        <span className="muted">Original sandbox media</span>
      </section>
      <ErrorNote>{catalog.error && errorText(catalog.error)}</ErrorNote>
      <div className="catalog-grid">
        {catalog.data?.map((item, i) => (
          <button
            className={"content-card content-" + i}
            key={item.id}
            onClick={() => {
              setContent(item.id);
              account ? setCreating(true) : navigate("/signin");
            }}
          >
            <div className="content-poster">
              <span className="poster-number">0{i + 1}</span>
              {item.kind.toLowerCase().includes("live") ? (
                <Radio size={54} />
              ) : (
                <Clapperboard size={54} />
              )}
              <Pill live={item.kind.toLowerCase().includes("live")}>
                {item.kind.toLowerCase().includes("live")
                  ? "LIVE · 120s DVR"
                  : `${Math.round(item.durationMs / 60000)} MIN · VOD`}
              </Pill>
            </div>
            <div className="content-meta">
              <h3>{item.title}</h3>
              <p>Synthetic signals. Real shared moments.</p>
              <ArrowRight size={18} />
            </div>
          </button>
        ))}
      </div>
      {(creating || created) && (
        <div className="modal-backdrop">
          <section
            className="panel modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="create-title"
          >
            <Button
              variant="ghost"
              className="modal-close"
              aria-label="Close create party"
              onClick={() => {
                setCreating(false);
                setCreated(null);
              }}
            >
              ×
            </Button>
            <p className="eyebrow">YOUR CIRCLE, YOUR ROOM</p>
            <h2 id="create-title">
              {created ? "Your room is ready" : "Plan a watch party"}
            </h2>
            {created ? (
              <>
                <p>
                  Invitations are queued for delivery to Mailpit. Each link
                  works only for its invited email.
                </p>
                <div className="invite-list">
                  {created.invitations?.map((inv) => (
                    <div key={inv.invitationId}>
                      <span>{inv.email}</span>
                      <Button
                        variant="ghost"
                        onClick={async () => {
                          await navigator.clipboard.writeText(
                            new URL(inv.url, location.origin).href,
                          );
                          setCopied(inv.invitationId);
                        }}
                      >
                        {copied === inv.invitationId ? (
                          <Check size={15} />
                        ) : (
                          <Copy size={15} />
                        )}
                        Copy private link
                      </Button>
                    </div>
                  ))}
                </div>
                <Button asChild>
                  <Link to={"/party/" + created.partyId}>
                    Enter room <ArrowRight size={16} />
                  </Link>
                </Button>
              </>
            ) : (
              <form onSubmit={create}>
                <p>
                  Premium hosts can create one party per seven days. Rooms last
                  24 hours.
                </p>
                <label className="field">
                  <span>Start with</span>
                  <select
                    value={content}
                    onChange={(e) => setContent(e.target.value)}
                  >
                    {catalog.data?.map((i) => (
                      <option key={i.id} value={i.id}>
                        {i.title}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="field">
                  <span>Guest emails</span>
                  <textarea
                    value={emails}
                    onChange={(e) => setEmails(e.target.value)}
                    placeholder="guest.a@example.test, guest.b@example.test"
                    rows={4}
                    required
                  />
                  <small>
                    1–99 invited addresses. The guest list is fixed when you
                    create the room.
                  </small>
                </label>
                <ErrorNote>{error}</ErrorNote>
                <Button disabled={busy || !account?.premium}>
                  {busy
                    ? "Creating…"
                    : account?.premium
                      ? "Create & send invitations"
                      : "Premium is required to host"}
                </Button>
              </form>
            )}
          </section>
        </div>
      )}
    </main>
  );
}
