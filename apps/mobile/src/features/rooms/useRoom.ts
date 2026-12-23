import {
  RoomConnection,
  asDeletedMessageId,
  asMessage,
  asTimer,
  mergeMessages,
  roomSocketUrl,
  type ConnectionStatus,
  type Person,
  type RoomDetail,
  type RoomMessage,
  type RoomResource,
  type RoomTask,
  type SocketLike,
} from "@campusos/api-contracts";
import { useCallback, useEffect, useRef, useState } from "react";
import { BASE_URL, ApiRequestError } from "../../lib/http";
import { getRoom, getTicket, listBlocks, listMessages, listResources, listTasks } from "./api";

const msgOf = (e: unknown) => (e instanceof ApiRequestError ? e.message : "Something went wrong. Please try again.");

/** All of a room's data plus its live connection. Writes happen elsewhere, through REST. */
export function useRoom(id: string, onGone: () => void) {
  const [detail, setDetail] = useState<RoomDetail | null>(null);
  const [messages, setMessages] = useState<RoomMessage[]>([]);
  const [hasMore, setHasMore] = useState(false);
  const [tasks, setTasks] = useState<RoomTask[]>([]);
  const [resources, setResources] = useState<RoomResource[]>([]);
  const [blocked, setBlocked] = useState<Person[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<ConnectionStatus>("connecting");
  const [startSeq, setStartSeq] = useState<number | null>(null);
  const connRef = useRef<RoomConnection | null>(null);
  const gone = useRef(onGone);
  gone.current = onGone;
  const alive = useRef(true);
  useEffect(() => () => { alive.current = false; }, []);

  const loadDetail = useCallback(async () => {
    try {
      const d = await getRoom(id);
      if (!alive.current) return null;
      setDetail(d);
      setStartSeq((s) => s ?? d.room.last_seq);
      return d;
    } catch (e) {
      if (!alive.current) return null;
      if (e instanceof ApiRequestError && e.status === 404) gone.current();
      else setError(msgOf(e));
      return null;
    }
  }, [id]);
  const loadMessages = useCallback(async () => {
    try {
      const p = await listMessages(id);
      if (alive.current) { setMessages(p.items); setHasMore(p.has_more); }
    } catch (e) { if (alive.current) setError(msgOf(e)); }
  }, [id]);
  const loadTasks = useCallback(async () => { try { const r = await listTasks(id); if (alive.current) setTasks(r.items); } catch (e) { if (alive.current) setError(msgOf(e)); } }, [id]);
  const loadResources = useCallback(async () => { try { const r = await listResources(id); if (alive.current) setResources(r.items); } catch (e) { if (alive.current) setError(msgOf(e)); } }, [id]);
  const loadBlocks = useCallback(async () => { try { const r = await listBlocks(); if (alive.current) setBlocked(r.items); } catch { /* optional */ } }, []);
  const loadOlder = useCallback(async () => {
    const first = messages[0]?.seq;
    try {
      const p = await listMessages(id, first);
      if (alive.current) { setMessages((m) => mergeMessages(m, p.items)); setHasMore(p.has_more); }
    } catch (e) { if (alive.current) setError(msgOf(e)); }
  }, [id, messages]);

  useEffect(() => {
    void loadDetail();
    void loadMessages();
    void loadTasks();
    void loadResources();
    void loadBlocks();
  }, [loadDetail, loadMessages, loadTasks, loadResources, loadBlocks]);

  const ready = startSeq !== null;
  useEffect(() => {
    if (!ready) return;
    const conn: RoomConnection = new RoomConnection({
      getTicket: async () => (await getTicket(id)).ticket,
      urlFor: (ticket, after) => roomSocketUrl(BASE_URL, id, ticket, after),
      createSocket: (url) => new WebSocket(url) as unknown as SocketLike,
      initialSeq: startSeq ?? 0,
      onStatus: setStatus,
      onRejected: () => gone.current(),
      onResync: () => {
        void (async () => {
          const d = await loadDetail();
          void loadMessages();
          void loadTasks();
          void loadResources();
          if (d) conn.rebase(d.room.last_seq);
        })();
      },
      onEvent: (e) => {
        const msg = asMessage(e);
        if (msg) return void setMessages((m) => mergeMessages(m, [msg]));
        const del = asDeletedMessageId(e);
        if (del) return void setMessages((m) => m.filter((x) => x.id !== del));
        const timer = asTimer(e);
        if (timer) return void setDetail((d) => (d ? { ...d, timer } : d));
        switch (e.type) {
          case "tasks.changed": void loadTasks(); break;
          case "resources.changed": void loadResources(); break;
          case "members.changed":
          case "presence.changed":
          case "room.changed":
          case "room.closed": void loadDetail(); break;
        }
      },
    });
    connRef.current = conn;
    conn.start();
    return () => { conn.stop(); connRef.current = null; };
    // startSeq is only the starting point; later events advance the connection itself
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, ready]);

  return { detail, messages, hasMore, tasks, resources, blocked, error, setError, status, setMessages, loadDetail, loadMessages, loadTasks, loadResources, loadBlocks, loadOlder };
}
