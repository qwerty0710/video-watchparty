import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  ArrowRight,
  Crown,
  LogOut,
  MessageCircle,
  Pause,
  Play,
  Send,
  ShieldCheck,
  Users,
} from "lucide-react";
import { api, errorText } from "./api";
import { useAuth } from "./auth";
import { REACTIONS, type Quota } from "./domain";
import { useCatalog } from "./home";
import { PartyPlayer, type PlayerHandle } from "./PartyPlayer";
import { useRoom } from "./useRoom";
import { useViewingSession } from "./useViewingSession";
import { Avatar, Button, ErrorNote, Pill } from "./ui";
export function Party() {
  const { id = "" } = useParams();
  const auth = useAuth();
  if (!auth.account)
    return (
      <main className="narrow panel">
        <h1>Your private room awaits</h1>
        <p>Sign in with your invited email to continue.</p>
        <Button asChild>
          <Link to="/signin">
            Sign in <ArrowRight size={16} />
          </Link>
        </Button>
      </main>
    );
  return <Room partyId={id} premium={auth.account.premium} />;
}
function Room({ partyId, premium }: { partyId: string; premium: boolean }) {
  const room = useRoom(partyId);
  const navigate = useNavigate();
  const client = useQueryClient();
  const auth = useAuth();
  const viewing = useViewingSession(
    partyId,
    room.lease,
    room.snapshot,
    premium,
    room.clock,
    room.terminal,
  );
  const player = useRef<PlayerHandle>(null);
  const [text, setText] = useState("");
  const [seek, setSeek] = useState("0");
  const [busy, setBusy] = useState(false);
  const [showDiagnostics, setShowDiagnostics] = useState(false);
  const [confirmEnd, setConfirmEnd] = useState(false);
  const bottom = useRef<HTMLDivElement>(null);
  const catalog = useCatalog();
  const metadata = useQuery({
    queryKey: ["party", partyId],
    queryFn: () =>
      api<{ participants: NonNullable<typeof room.admission>["participants"] }>(
        `/parties/${partyId}`,
      ),
    enabled: !!room.admission && !room.terminal,
    refetchInterval: 5000,
  });
  const participants =
    metadata.data?.participants || room.admission?.participants || [];
  const quota = useQuery({
    queryKey: ["quota"],
    queryFn: () => api<Quota>("/quota"),
    refetchInterval: 10000,
  });
  const host = room.admission?.role?.toUpperCase() === "HOST";
  const snapshot = room.snapshot;
  const content = catalog.data?.find((i) => i.id === snapshot?.contentId);
  room.report.current = () =>
    player.current?.report() || {
      mediaSequence: 0,
      observedSequence: snapshot?.sequence || 0,
      contentId: snapshot?.contentId || null,
      contentRevision: snapshot?.contentRevision || 0,
      readiness: "LOADING",
      requestedState: "PAUSED",
      positionMs: 0,
      programTime: null,
    };
  useEffect(() => {
    bottom.current?.scrollIntoView({ block: "nearest" });
  }, [room.messages.length]);
  function command(action: string, extra: Record<string, unknown> = {}) {
    if (!snapshot) return;
    if (action === "PLAY") {
      const report = player.current?.intent("PLAYING");
      if (!report || report.readiness !== "READY") {
        room.setError("Wait until your media is ready before resuming.");
        return;
      }
      room.send("host.media", report);
      room.send("playback.command", {
        hostEpoch: snapshot.hostEpoch,
        contentRevision: snapshot.contentRevision,
        action,
        mediaSequence: report.mediaSequence,
        ...extra,
      });
    } else {
      if (action === "PAUSE") player.current?.intent("PAUSED");
      room.send("playback.command", {
        hostEpoch: snapshot.hostEpoch,
        contentRevision: snapshot.contentRevision,
        action,
        ...extra,
      });
    }
  }
  async function sendChat(e: FormEvent) {
    e.preventDefault();
    if (!text.trim() || [...text].length > 2000) return;
    if (
      room.send("chat.send", { clientMessageId: crypto.randomUUID(), text })
    ) {
      setText("");
    } else room.setError("Chat is reconnecting. Your message was not sent.");
  }
  async function purchase() {
    setBusy(true);
    try {
      await api("/demo/purchases", { idempotencyKey: crypto.randomUUID() });
      auth.refresh();
      void client.invalidateQueries({ queryKey: ["quota"] });
    } catch (e) {
      room.setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  async function end() {
    try {
      await api(`/parties/${partyId}/end`, {});
      await room.leave();
      navigate("/");
    } catch (e) {
      room.setError(errorText(e));
    }
  }
  if (!room.admission || !snapshot || !room.lease)
    return (
      <main className="narrow panel">
        <Pill>PRIVATE WATCH PARTY</Pill>
        <h1>
          {room.transferEpoch
            ? "Continue on this device?"
            : "Opening your room"}
        </h1>
        <p>
          {room.transferEpoch
            ? "Another device is already in this room. Transfer explicitly to pause and fence that device."
            : room.status}
        </p>
        <ErrorNote>{room.error}</ErrorNote>
        {room.transferEpoch ? (
          <Button onClick={() => void room.admit(true)}>
            Transfer to this device
          </Button>
        ) : (
          <Button variant="secondary" onClick={() => void room.admit()}>
            Retry admission
          </Button>
        )}
        <Button variant="ghost" asChild>
          <Link to="/">Back home</Link>
        </Button>
      </main>
    );
  const available =
    quota.data?.availableMs ?? room.admission.quota?.availableMs;
  return (
    <main className="page room-page">
      {!premium && (
        <div className="purchase-banner">
          <span>
            <Crown size={17} /> More moments, without the meter.{" "}
            <small>
              {available === undefined
                ? ""
                : `${(available / 3600000).toFixed(2)}h sponsored allowance available`}
            </small>
          </span>
          <Button variant="ghost" onClick={purchase} disabled={busy}>
            Try Premium · sandbox <ArrowRight size={14} />
          </Button>
        </div>
      )}
      <div className="room-heading">
        <div>
          <Link to="/" className="subtle-link">
            <ArrowLeft size={14} />
            Your parties
          </Link>
          <h1>{content?.title || "Your private watch party"}</h1>
          <div className="room-meta">
            <Pill live={room.status === "Connected"}>{room.status}</Pill>
            <span>
              <Users size={14} />
              {participants.length || 1} in the room
            </span>
            <span>
              <ShieldCheck size={14} />
              Invite only
            </span>
          </div>
        </div>
        <Button
          variant="secondary"
          onClick={async () => {
            try {
              await room.leave();
              navigate("/");
            } catch (e) {
              room.setError(errorText(e));
            }
          }}
        >
          <LogOut size={16} />
          Leave room
        </Button>
      </div>
      <ErrorNote>{room.error || viewing.error}</ErrorNote>
      {room.transferEpoch && (
        <div className="notice">
          This room moved to another device.{" "}
          <Button variant="secondary" onClick={() => void room.admit(true)}>
            Transfer back to this device
          </Button>
        </div>
      )}
      <div className="room-grid">
        <div className="watch-column">
          <PartyPlayer
            ref={player}
            snapshot={snapshot}
            lease={room.lease}
            session={viewing.session}
            permit={viewing.permit}
            getPermit={viewing.getPermit}
            clock={room.clock}
            host={host}
            live={content?.kind.toUpperCase() === "LIVE"}
            durationMs={content?.durationMs}
            terminal={room.terminal}
            onReport={(r) => room.send("host.media", r)}
            onInterval={viewing.reportInterval}
            onEnded={() => host && command("PAUSE")}
          />
          <div className="watch-info">
            <div>
              <h2>
                {host
                  ? "You set the pace."
                  : "A shared screen. A shared moment."}
              </h2>
              <p>
                {host
                  ? "Your guests follow your playback. Resume explicitly when everyone is ready."
                  : "Playback follows your host. Settle in and enjoy the company."}
              </p>
            </div>
            <Pill>
              {host ? (
                <>
                  <Crown size={13} /> HOST
                </>
              ) : premium ? (
                "PREMIUM GUEST"
              ) : (
                "SPONSORED GUEST"
              )}
            </Pill>
          </div>
          {host && !room.terminal && (
            <section className="panel host-controls">
              <div className="section-title">
                <h3>Host controls</h3>
                <Pill>{snapshot.hostReadiness || "LOADING"}</Pill>
              </div>
              <div className="control-row">
                <Button
                  onClick={() =>
                    command(snapshot.state === "PLAYING" ? "PAUSE" : "PLAY")
                  }
                >
                  {snapshot.state === "PLAYING" ? (
                    <Pause size={17} />
                  ) : (
                    <Play size={17} />
                  )}{" "}
                  {snapshot.state === "PLAYING"
                    ? "Pause room"
                    : "Play for everyone"}
                </Button>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    const positionMs = Math.round(Number(seek) * 1000);
                    command("SEEK", {
                      positionMs,
                      programTime: content?.kind.toLowerCase().includes("live")
                        ? player.current?.programTime(positionMs)
                        : undefined,
                    });
                  }}
                >
                  <input
                    aria-label="Seek seconds"
                    type="number"
                    min="0"
                    value={seek}
                    onChange={(e) => setSeek(e.target.value)}
                    step="1"
                  />
                  <Button variant="secondary">Seek seconds</Button>
                </form>
                <select
                  aria-label="Change content"
                  value={snapshot.contentId || ""}
                  onChange={(e) =>
                    command("CHANGE_CONTENT", { contentId: e.target.value })
                  }
                >
                  {catalog.data?.map((i) => (
                    <option value={i.id} key={i.id}>
                      {i.title}
                    </option>
                  ))}
                </select>
              </div>
            </section>
          )}
          <section className="panel people-panel">
            <h3>
              <Users size={17} />
              In good company
            </h3>
            <div className="people-list">
              {participants.map((p, i) => (
                <div key={p.accountId || i}>
                  <Avatar className="person-avatar" name={p.displayName} />
                  <div>
                    <strong>{p.displayName || "Party guest"}</strong>
                    <small>
                      {p.role?.toUpperCase() === "HOST" ? "Host" : "Guest"}
                    </small>
                  </div>
                  {p.role?.toUpperCase() === "HOST" && <Crown size={14} />}
                </div>
              ))}
            </div>
          </section>
          <div className="room-footer">
            <button
              className="subtle-link"
              onClick={() => setShowDiagnostics((x) => !x)}
            >
              {showDiagnostics ? "Hide" : "Show"} sync diagnostics
            </button>
            <span>
              Room closes {new Date(snapshot.partyExpiresAt).toLocaleString()}
            </span>
            {host && (
              <button
                className="subtle-link danger-text"
                onClick={() => setConfirmEnd(true)}
              >
                End party
              </button>
            )}
          </div>
          {showDiagnostics && (
            <div className="diagnostics" data-testid="sync-diagnostics">
              <span>
                Epoch <b>{snapshot.hostEpoch}</b>
              </span>
              <span>
                Authority{" "}
                <b data-testid="authority-version">
                  {snapshot.authorityVersion}
                </b>
              </span>
              <span>
                Sequence <b>{snapshot.sequence}</b>
              </span>
              <span>
                Authority cutoff <b>{snapshot.authorityValidUntil}</b>
              </span>
              <span>
                Device{" "}
                <b>
                  {room.lease.epoch}/{room.lease.connectionGeneration}
                </b>
              </span>
              <span>
                Live program anchor{" "}
                <b data-testid="program-anchor">
                  {snapshot.anchorProgramTime || "none"}
                </b>
              </span>
              <span>
                Viewing <b>{viewing.session?.billingClass || "opening"}</b>
              </span>
              <span>
                Permit <b>{viewing.permit?.validUntil || "none"}</b>
              </span>
            </div>
          )}
        </div>
        <aside className="panel chat-panel">
          <div className="chat-heading">
            <h3>
              <MessageCircle size={18} />
              The conversation
            </h3>
            <span className="dot" />
          </div>
          <div className="chat-messages" aria-live="polite">
            {room.messages.length === 0 && (
              <div className="chat-empty">
                <MessageCircle size={30} />
                <h3>Break the silence</h3>
                <p>
                  Big plot twists deserve a reaction.
                  <br />
                  Say hello to your circle.
                </p>
              </div>
            )}
            {room.messages.map((m, i) => (
              <div className="chat-message" key={m.id || i}>
                <Avatar className="chat-avatar" name={m.senderDisplayName || m.displayName} />
                <div>
                  <div>
                    <strong>
                      {m.senderDisplayName || m.displayName || "Party guest"}
                    </strong>
                    <time>
                      {m.createdAt
                        ? new Date(m.createdAt).toLocaleTimeString([], {
                            hour: "2-digit",
                            minute: "2-digit",
                          })
                        : ""}
                    </time>
                  </div>
                  <p>{m.text}</p>
                </div>
              </div>
            ))}
            <div ref={bottom} />
          </div>
          <div className="reaction-row">
            {REACTIONS.map((emoji) => (
              <button
                key={emoji}
                aria-label={"React " + emoji}
                disabled={room.terminal}
                onClick={() =>
                  room.send("reaction.send", {
                    emoji,
                    clientReactionId: crypto.randomUUID(),
                  })
                }
              >
                {emoji}
              </button>
            ))}
          </div>
          <form className="chat-composer" onSubmit={sendChat}>
            <input
              aria-label="Chat message"
              placeholder={
                room.terminal ? "This party has ended" : "Send a message…"
              }
              value={text}
              onChange={(e) => setText(e.target.value)}
              disabled={room.terminal}
              maxLength={4000}
            />
            <Button
              aria-label="Send message"
              disabled={
                room.terminal || !text.trim() || [...text].length > 2000
              }
            >
              <Send size={17} />
            </Button>
          </form>
          <small className="chat-privacy">
            <ShieldCheck size={12} />
            Just your room. Chat expires with the party.
          </small>
        </aside>
      </div>
      <div className="reaction-float" aria-live="polite">
        {room.reactions.join(" ")}
      </div>
      {confirmEnd && (
        <div className="modal-backdrop">
          <section className="panel modal" role="dialog" aria-modal="true">
            <h2>End this party?</h2>
            <p>Playback and chat stop for everyone. This room cannot reopen.</p>
            <Button variant="danger" onClick={() => void end()}>
              End party for everyone
            </Button>
            <Button variant="ghost" onClick={() => setConfirmEnd(false)}>
              Keep watching
            </Button>
          </section>
        </div>
      )}
    </main>
  );
}
