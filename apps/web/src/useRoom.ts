import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError, deviceSessionId, errorText } from "./api";
import {
  acceptSnapshot,
  MonoClock,
  type Admission,
  type HostReport,
  type Lease,
  type Snapshot,
} from "./domain";
export type ChatMessage = {
  id: string;
  clientMessageId?: string;
  senderDisplayName?: string;
  displayName?: string;
  text: string;
  createdAt?: string;
};
export function useRoom(partyId: string) {
  const [admission, setAdmission] = useState<Admission | null>(null);
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [lease, setLease] = useState<Lease | null>(null);
  const [status, setStatus] = useState("Connecting");
  const [error, setError] = useState("");
  const [transferEpoch, setTransferEpoch] = useState<number | null>(null);
  const [terminal, setTerminal] = useState(false);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [reactions, setReactions] = useState<string[]>([]);
  const clock = useRef(new MonoClock());
  const socket = useRef<WebSocket | null>(null);
  const currentSnapshot = useRef<Snapshot | null>(null);
  const report = useRef<(() => HostReport) | null>(null);
  const currentLease = useRef<Lease | null>(null);
  const stopped = useRef(false);
  const readinessRecovery = useRef(false);
  const fenced = useRef(false);
  const reconnect = useRef<ReturnType<typeof setTimeout> | null>(null);
  const apply = useCallback((next: Snapshot) => {
    if (
      next &&
      typeof next.authorityVersion === "number" &&
      acceptSnapshot(currentSnapshot.current, next)
    ) {
      currentSnapshot.current = next;
      setSnapshot(next);
    }
  }, []);
  const send = useCallback(
    (type: string, payload: unknown, requestId = crypto.randomUUID()) => {
      const l = currentLease.current;
      if (
        !l ||
        !socket.current ||
        socket.current.readyState !== WebSocket.OPEN ||
        fenced.current
      )
        return false;
      socket.current.send(
        JSON.stringify({
          v: 1,
          type,
          requestId,
          partyId,
          deviceSessionId: l.deviceSessionId,
          deviceEpoch: l.epoch,
          connectionGeneration: l.connectionGeneration,
          payload,
        }),
      );
      return true;
    },
    [partyId],
  );
  const addMessage = useCallback(
    (m: ChatMessage) =>
      setMessages((old) =>
        old.some(
          (x) =>
            x.id === m.id ||
            (m.clientMessageId && x.clientMessageId === m.clientMessageId),
        )
          ? old
          : [...old, m].slice(-50),
      ),
    [],
  );
  const connect = useRef<(a: Admission) => void>(() => {});
  const admit = useCallback(
    async (transfer = false) => {
      setError("");
      try {
        const a = transfer
          ? await api<Admission>(`/parties/${partyId}/device/transfer`, {
              deviceSessionId,
              expectedEpoch: transferEpoch,
            })
          : await api<Admission>(`/parties/${partyId}/admissions`, {
              deviceSessionId,
            });
        if (stopped.current) return;
        fenced.current = false;
        currentLease.current = a.deviceLease;
        setLease(a.deviceLease);
        setAdmission(a);
        clock.current.sample(
          a.serverTime || a.snapshot.serverTime,
          performance.now(),
        );
        apply(a.snapshot);
        setTransferEpoch(null);
        setTerminal(false);
        connect.current(a);
        const history = await api<{ messages: ChatMessage[] } | ChatMessage[]>(
          `/parties/${partyId}/chat?limit=50`,
        );
        if (!stopped.current)
          setMessages(
            Array.isArray(history) ? history : history.messages || [],
          );
      } catch (e) {
        setError(errorText(e));
        setStatus("Admission required");
        if (e instanceof ApiError && e.code === "DEVICE_IN_USE")
          setTransferEpoch(Number(e.details.currentEpoch || 1));
        if (e instanceof ApiError && e.status === 410) {
          setTerminal(true);
          setMessages([]);
          setStatus("Party ended");
        }
      }
    },
    [partyId, apply, transferEpoch],
  );
  connect.current = (a) => {
    socket.current?.close();
    const url = new URL(
      a.socketUrl || "/ws?partyId=" + encodeURIComponent(partyId),
      location.origin,
    );
    url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(url);
    socket.current = ws;
    ws.onopen = () => {
      if (socket.current !== ws) return;
      setStatus("Connected");
      send("snapshot.request", {
        lastEpoch: currentSnapshot.current?.hostEpoch || 0,
        lastSequence: currentSnapshot.current?.sequence || 0,
      });
      send("clock.ping", { clientMonoMs: performance.now() });
    };
    ws.onmessage = (event) => {
      if (socket.current !== ws) return;
      try {
        const e = JSON.parse(event.data);
        if (e.partyId !== partyId) return;
        const p = e.payload || {};
        if (
          e.type === "playback.snapshot" ||
          e.type === "party.authority" ||
          e.type === "host.transferred"
        )
          apply(p.snapshot || p);
        if (e.type === "lease.renewed") {
          if (readinessRecovery.current) {
            readinessRecovery.current = false;
            setError("");
          }
          const next = p.deviceLease || p.lease || (p.epoch ? p : null);
          if (next) {
            currentLease.current = next;
            setLease(next);
          }
        }
        if (e.type === "clock.pong") {
          const sent = p.clientMonoMs;
          const server = p.sentAt || p.serverSendTime || e.serverTime;
          if (typeof sent === "number")
            clock.current.sample(server, performance.now(), sent);
        }
        if (e.type === "chat.message" || e.type === "chat.accepted") {
          const m = p.message || p;
          if (m.id && m.text) addMessage(m);
        }
        if (e.type === "reaction.batch") {
          const items = p.reactions || p.items || [];
          setReactions(items.map((x: { emoji: string }) => x.emoji));
          setTimeout(() => setReactions([]), 2000);
        }
        if (e.type === "participant.changed") {
          setAdmission((prev) =>
            prev
              ? { ...prev, participants: p.participants || prev.participants }
              : prev,
          );
        }
        if (e.type === "party.expired" || e.type === "party.ended") {
          setTerminal(true);
          setMessages([]);
          setStatus("Party ended");
        }
        if (e.type === "device.replaced") {
          fenced.current = true;
          setTerminal(true);
          setStatus("Device replaced");
          setError(
            "This room moved to another device. Use an explicit transfer to return.",
          );
          setTransferEpoch(
            Number(
              p.currentEpoch || p.epoch || currentLease.current!.epoch + 1,
            ),
          );
          ws.close();
        }
        if (e.type === "command.error") {
          if ((p.code || p.error?.code) === "STALE_MEDIA_REPORT") {
            readinessRecovery.current = true;
            send("snapshot.request", {
              lastEpoch: currentSnapshot.current?.hostEpoch || 0,
              lastSequence: currentSnapshot.current?.sequence || 0,
            });
          }
          setError(
            p.message || p.error?.message || p.code || "Command rejected",
          );
          if (p.code === "STALE_DEVICE" || p.error?.code === "STALE_DEVICE") {
            fenced.current = true;
            setTerminal(true);
            setTransferEpoch(
              Number(
                p.currentEpoch ||
                  p.error?.currentEpoch ||
                  currentLease.current!.epoch + 1,
              ),
            );
            ws.close();
          }
          if (p.snapshot) apply(p.snapshot);
        }
      } catch {
        setError("The server sent an unreadable room update.");
      }
    };
    ws.onclose = () => {
      if (stopped.current || socket.current !== ws || fenced.current) return;
      setStatus("Reconnecting");
      reconnect.current = setTimeout(() => void admit(), 2000);
    };
    ws.onerror = () => setStatus("Connection interrupted");
  };
  useEffect(() => {
    stopped.current = false;
    void admit();
    return () => {
      stopped.current = true;
      if (reconnect.current) clearTimeout(reconnect.current);
      socket.current?.close();
    };
  }, [partyId]);
  useEffect(() => {
    const timer = setInterval(() => {
      const l = currentLease.current;
      if (!l || fenced.current || terminal) return;
      const isHost = admission?.role?.toUpperCase() === "HOST";
      if (isHost && !report.current) return;
      send("lease.renew", {
        expectedEpoch: l.epoch,
        ...(isHost ? { hostReport: report.current!() } : {}),
      });
    }, 1500);
    const ping = setInterval(
      () => send("clock.ping", { clientMonoMs: performance.now() }),
      10000,
    );
    return () => {
      clearInterval(timer);
      clearInterval(ping);
    };
  }, [admission?.role, send, terminal]);
  useEffect(() => {
    if (!snapshot || terminal) return;
    const delay =
      clock.current.deadline(snapshot.partyExpiresAt) - performance.now();
    const timer = setTimeout(
      () => {
        setTerminal(true);
        setMessages([]);
        setStatus("Party expired");
        fenced.current = true;
        socket.current?.close();
      },
      Math.max(0, Math.min(delay, 2147483647)),
    );
    return () => clearTimeout(timer);
  }, [snapshot?.partyExpiresAt, terminal]);
  const leave = async () => {
    fenced.current = true;
    setTerminal(true);
    socket.current?.close();
    const l = currentLease.current;
    if (l)
      await api(`/parties/${partyId}/leave`, {
        deviceSessionId: l.deviceSessionId,
        deviceEpoch: l.epoch,
      });
  };
  return {
    admission,
    snapshot,
    lease,
    status,
    error,
    setError,
    transferEpoch,
    terminal,
    messages,
    reactions,
    clock: clock.current,
    report,
    send,
    admit,
    leave,
  };
}
