import {
  RoomConnection,
  asDeletedMessageId,
  asMessage,
  asTimer,
  mergeMessages,
  roomSocketUrl,
  type ConnectionStatus,
  type RoomDetail,
  type SocketLike,
} from "@campusos/api-contracts";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { getRoom, getTicket, keys } from "./api";

const API_BASE: string = import.meta.env.VITE_API_BASE_URL ?? "";

/** Same-origin in development (the Vite proxy forwards WebSockets); otherwise the configured API origin. */
function apiOrigin(): string {
  return API_BASE !== "" ? API_BASE : window.location.origin;
}

/**
 * Keeps a room's cached data live. Most events only say "this changed"; they invalidate the
 * matching query so the data comes back through the normal authorised REST endpoint.
 * Chat messages and timer changes carry their data and are written straight to the cache.
 */
export function useRoomLive(roomId: string, startSeq: number | null, onGone: () => void): ConnectionStatus {
  const qc = useQueryClient();
  const [status, setStatus] = useState<ConnectionStatus>("connecting");
  const seq = useRef(startSeq);
  const gone = useRef(onGone);
  gone.current = onGone;
  const ready = startSeq !== null;
  if (seq.current === null) seq.current = startSeq;

  useEffect(() => {
    if (!ready) return;
    const conn: RoomConnection = new RoomConnection({
      getTicket: async () => (await getTicket(roomId)).ticket,
      urlFor: (ticket, after) => roomSocketUrl(apiOrigin(), roomId, ticket, after),
      createSocket: (url) => new WebSocket(url) as unknown as SocketLike,
      initialSeq: seq.current ?? 0,
      onStatus: setStatus,
      onRejected: () => gone.current(),
      onResync: () => {
        void (async () => {
          const d = await qc.fetchQuery({ queryKey: keys.detail(roomId), queryFn: ({ signal }) => getRoom(roomId, signal), staleTime: 0 });
          void qc.invalidateQueries({ queryKey: ["rooms", roomId] });
          conn.rebase(d.room.last_seq);
        })();
      },
      onEvent: (e) => {
        const msg = asMessage(e);
        if (msg) {
          qc.setQueryData<{ items: ReturnType<typeof mergeMessages>; has_more: boolean }>(keys.messages(roomId), (old) => ({ items: mergeMessages(old?.items ?? [], [msg]), has_more: old?.has_more ?? false }));
          return;
        }
        const del = asDeletedMessageId(e);
        if (del) {
          qc.setQueryData<{ items: { id: string }[]; has_more: boolean }>(keys.messages(roomId), (old) => (old ? { ...old, items: old.items.filter((m) => m.id !== del) } : old));
          return;
        }
        const timer = asTimer(e);
        if (timer) {
          qc.setQueryData<RoomDetail>(keys.detail(roomId), (old) => (old ? { ...old, timer } : old));
          return;
        }
        switch (e.type) {
          case "tasks.changed":
            void qc.invalidateQueries({ queryKey: keys.tasks(roomId) });
            break;
          case "resources.changed":
            void qc.invalidateQueries({ queryKey: keys.resources(roomId) });
            break;
          case "members.changed":
          case "presence.changed":
          case "room.changed":
          case "room.closed":
            void qc.invalidateQueries({ queryKey: keys.detail(roomId) });
            break;
        }
      },
    });
    conn.start();
    return () => conn.stop();
  }, [roomId, ready, qc]);

  return status;
}
