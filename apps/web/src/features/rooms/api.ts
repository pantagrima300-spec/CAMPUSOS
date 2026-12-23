import {
  discoverItemSchema,
  inviteCodeSchema,
  listOf,
  messagePageSchema,
  messageSchema,
  personSchema,
  reportSchema,
  resourceSchema,
  roomDetailSchema,
  roomSchema,
  taskSchema,
  ticketSchema,
  timerSchema,
  type RoomInput,
  type TaskInput,
  type TimerAction,
} from "@campusos/api-contracts";
import { authedHttp } from "../../lib/session";

const P = "/rooms";
export const keys = {
  list: ["rooms", "mine"] as const,
  discover: (q: string) => ["rooms", "discover", q] as const,
  detail: (id: string) => ["rooms", id, "detail"] as const,
  messages: (id: string) => ["rooms", id, "messages"] as const,
  tasks: (id: string) => ["rooms", id, "tasks"] as const,
  resources: (id: string) => ["rooms", id, "resources"] as const,
  reports: (id: string) => ["rooms", id, "reports"] as const,
  blocks: ["rooms", "blocks"] as const,
};

export const myRooms = (signal?: AbortSignal) => authedHttp(P, listOf(roomSchema), { signal });
export const discover = (q: string, signal?: AbortSignal) => authedHttp(`${P}/discover?q=${encodeURIComponent(q)}`, listOf(discoverItemSchema), { signal });
export const createRoom = (b: RoomInput) => authedHttp(P, roomSchema, { method: "POST", body: b });
export const joinByCode = (invite_code: string) => authedHttp(`${P}/join`, roomDetailSchema, { method: "POST", body: { invite_code } });
export const joinOpen = (id: string) => authedHttp(`${P}/${id}/join`, roomDetailSchema, { method: "POST", body: {} });
export const getRoom = (id: string, signal?: AbortSignal) => authedHttp(`${P}/${id}`, roomDetailSchema, { signal });
export const updateRoom = (id: string, b: RoomInput) => authedHttp(`${P}/${id}`, roomDetailSchema, { method: "PUT", body: b });
export const leaveRoom = (id: string) => authedHttp(`${P}/${id}/leave`, null, { method: "POST", body: {} });
export const closeRoom = (id: string) => authedHttp(`${P}/${id}/close`, null, { method: "POST", body: {} });
export const newInviteCode = (id: string) => authedHttp(`${P}/${id}/invite-code`, inviteCodeSchema, { method: "POST", body: {} });
export const removeMember = (id: string, uid: string) => authedHttp(`${P}/${id}/members/${uid}`, null, { method: "DELETE" });
export const setRole = (id: string, uid: string, role: "moderator" | "member") => authedHttp(`${P}/${id}/members/${uid}`, null, { method: "PATCH", body: { role } });
export const getTicket = (id: string) => authedHttp(`${P}/${id}/ticket`, ticketSchema, { method: "POST", body: {} });

export const listTasks = (id: string, signal?: AbortSignal) => authedHttp(`${P}/${id}/tasks`, listOf(taskSchema), { signal });
export const createTask = (id: string, b: TaskInput) => authedHttp(`${P}/${id}/tasks`, taskSchema, { method: "POST", body: b });
export const patchTask = (id: string, tid: string, b: Record<string, unknown>) => authedHttp(`${P}/${id}/tasks/${tid}`, taskSchema, { method: "PATCH", body: b });
export const deleteTask = (id: string, tid: string) => authedHttp(`${P}/${id}/tasks/${tid}`, null, { method: "DELETE" });

export const listMessages = (id: string, beforeSeq?: number, signal?: AbortSignal) =>
  authedHttp(`${P}/${id}/messages${beforeSeq ? `?before_seq=${beforeSeq}` : ""}`, messagePageSchema, { signal });
export const sendMessage = (id: string, content: string) => authedHttp(`${P}/${id}/messages`, messageSchema, { method: "POST", body: { content } });
export const deleteMessage = (id: string, mid: string) => authedHttp(`${P}/${id}/messages/${mid}`, null, { method: "DELETE" });

export const postTimer = (id: string, a: TimerAction) => authedHttp(`${P}/${id}/timer`, timerSchema, { method: "POST", body: a });

export const listResources = (id: string, signal?: AbortSignal) => authedHttp(`${P}/${id}/resources`, listOf(resourceSchema), { signal });
export const addResource = (id: string, b: { title: string; url: string }) => authedHttp(`${P}/${id}/resources`, listOf(resourceSchema), { method: "POST", body: b });
export const deleteResource = (id: string, rid: string) => authedHttp(`${P}/${id}/resources/${rid}`, null, { method: "DELETE" });

export const report = (id: string, b: { target_type: "message" | "user" | "room"; target_id: string | null; reason: string }) =>
  authedHttp(`${P}/${id}/reports`, null, { method: "POST", body: b });
export const listReports = (id: string, signal?: AbortSignal) => authedHttp(`${P}/${id}/reports`, listOf(reportSchema), { signal });

export const listBlocks = (signal?: AbortSignal) => authedHttp("/blocks", listOf(personSchema), { signal });
export const blockUser = (uid: string) => authedHttp(`/blocks/${uid}`, null, { method: "PUT", body: {} });
export const unblockUser = (uid: string) => authedHttp(`/blocks/${uid}`, null, { method: "DELETE" });
