import {
  clock,
  clockOffsetMs,
  messageInputSchema,
  mergeMessages,
  remainingSeconds,
  reportInputSchema,
  resourceInputSchema,
  roomInputSchema,
  taskInputSchema,
  timerLabel,
  validate,
  type Member,
  type RoomDetail,
  type RoomMessage,
  type RoomResource,
  type RoomTask,
  type Timer,
} from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { Button, Card, EmptyState, ErrorBanner, Field, Select } from "../../components/ui";
import { describeError, type FieldErrors } from "../../lib/forms";
import { fetchProfile } from "../auth/auth";
import * as api from "./api";
import { keys } from "./api";
import { useRoomLive } from "./useRoomLive";

type Role = "owner" | "moderator" | "member";
const isMod = (r: Role) => r === "owner" || r === "moderator";

// ---------------------------------------------------------------- timer

function TimerPanel({ id, timer, role, closed }: { id: string; timer: Timer; role: Role; closed: boolean }) {
  const [, setTick] = useState(0); // re-render trigger only: the clock is read fresh below
  const [minutes, setMinutes] = useState("25");
  const [banner, setBanner] = useState<string | null>(null);
  // The offset is taken when this timer value arrived, so a wrong device clock cannot skew the countdown.
  const offset = useMemo(() => clockOffsetMs(timer.server_time, Date.now()), [timer.server_time]);
  useEffect(() => {
    if (timer.status !== "running") return;
    const h = window.setInterval(() => setTick((n) => n + 1), 250);
    return () => window.clearInterval(h);
  }, [timer.status]);
  const left = remainingSeconds(timer, offset, Date.now());
  const run = useMutation({
    mutationFn: (a: Parameters<typeof api.postTimer>[1]) => api.postTimer(id, a),
    onSuccess: () => setBanner(null),
    onError: (e) => setBanner(describeError(e).banner),
  });
  const can = isMod(role) && !closed;
  const start = (phase: "focus" | "break", m: number) => run.mutate({ action: "start", phase, minutes: m });
  const custom = Number(minutes);
  const finished = timer.status === "finished" || (timer.status === "running" && left === 0);
  return (
    <Card>
      <h2 className="text-lg font-semibold">Shared timer</h2>
      <p className="text-sm text-ink-muted">{finished ? `${timer.phase === "focus" ? "Focus" : "Break"} finished` : timerLabel(timer, left)}</p>
      <p className="my-2 text-5xl font-bold tabular-nums" role="timer" aria-live="off" aria-label={`${clock(left)} remaining`}>{clock(timer.status === "idle" ? 0 : left)}</p>
      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      {can ? (
        <div className="space-y-2">
          <div className="flex flex-wrap gap-2">
            <Button onClick={() => start("focus", 25)} disabled={run.isPending}>Focus 25</Button>
            <Button variant="secondary" onClick={() => start("break", 5)} disabled={run.isPending}>Break 5</Button>
            {timer.status === "running" && !finished && <Button variant="secondary" onClick={() => run.mutate({ action: "pause" })}>Pause</Button>}
            {timer.status === "paused" && <Button variant="secondary" onClick={() => run.mutate({ action: "resume" })}>Resume</Button>}
            {timer.status !== "idle" && <Button variant="secondary" onClick={() => run.mutate({ action: "reset" })}>Reset</Button>}
          </div>
          <div className="flex items-end gap-2">
            <Field label="Custom minutes" value={minutes} onChange={(e) => setMinutes(e.target.value)} inputMode="numeric" maxLength={3} />
            <Button variant="secondary" onClick={() => start("focus", custom)} disabled={run.isPending || !Number.isInteger(custom) || custom < 1 || custom > 180}>Start focus</Button>
          </div>
        </div>
      ) : (
        <p className="text-xs text-ink-muted">Only the owner and moderators control the timer. Everyone sees the same countdown.</p>
      )}
    </Card>
  );
}

// ---------------------------------------------------------------- chat

function ChatPanel({ id, me, role, members, closed }: { id: string; me: string; role: Role; members: Member[]; closed: boolean }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.messages(id), queryFn: ({ signal }) => api.listMessages(id, undefined, signal) });
  const [text, setText] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [banner, setBanner] = useState<string | null>(null);
  const [reporting, setReporting] = useState<RoomMessage | null>(null);
  const [reason, setReason] = useState("");
  const send = useMutation({
    mutationFn: (content: string) => api.sendMessage(id, content),
    onSuccess: (m) => {
      setText("");
      setBanner(null);
      qc.setQueryData<{ items: RoomMessage[]; has_more: boolean }>(keys.messages(id), (old) => ({ items: mergeMessages(old?.items ?? [], [m]), has_more: old?.has_more ?? false }));
    },
    onError: (e) => setBanner(describeError(e).banner),
  });
  const del = useMutation({ mutationFn: (mid: string) => api.deleteMessage(id, mid), onSuccess: () => void qc.invalidateQueries({ queryKey: keys.messages(id) }), onError: (e) => setBanner(describeError(e).banner) });
  const rep = useMutation({
    mutationFn: (b: { mid: string; reason: string }) => api.report(id, { target_type: "message", target_id: b.mid, reason: b.reason }),
    onSuccess: () => {
      setReporting(null);
      setReason("");
      setBanner("Thanks. The room's moderators will see your report.");
    },
    onError: (e) => setBanner(describeError(e).banner),
  });
  const older = useMutation({
    mutationFn: () => api.listMessages(id, q.data?.items[0]?.seq),
    onSuccess: (page) => qc.setQueryData(keys.messages(id), { items: mergeMessages(q.data?.items ?? [], page.items), has_more: page.has_more }),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r = validate(messageInputSchema, { content: text });
    setError(r.errors?.content ?? null);
    if (r.data) send.mutate(r.data.content);
  };
  const known = new Set(members.map((m) => m.user_id));
  return (
    <Card>
      <h2 className="text-lg font-semibold">Chat</h2>
      {q.isError && <ErrorBanner>We could not load the chat.</ErrorBanner>}
      {q.data?.has_more && <Button variant="secondary" className="mb-2" onClick={() => older.mutate()} disabled={older.isPending}>Load earlier messages</Button>}
      <ol role="log" aria-live="polite" aria-label="Chat messages" className="max-h-96 space-y-2 overflow-y-auto">
        {q.data?.items.length === 0 && <li className="text-sm text-ink-muted">No messages yet. Say hello.</li>}
        {q.data?.items.map((m) => (
          <li key={m.id} className="rounded-lg bg-canvas px-3 py-2 text-sm">
            <p className="font-medium">{m.sender_name} <span className="text-xs font-normal text-ink-muted">{new Date(m.created_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}{m.sender_id && !known.has(m.sender_id) ? " · left the room" : ""}</span></p>
            <p className="whitespace-pre-wrap break-words">{m.content}</p>
            <p className="mt-1 flex gap-3 text-xs">
              {m.sender_id !== me && <button className="underline" onClick={() => setReporting(m)} aria-label={`Report message from ${m.sender_name}`}>Report</button>}
              {(m.sender_id === me || isMod(role)) && !closed && <button className="underline" onClick={() => del.mutate(m.id)} aria-label={`Delete message from ${m.sender_name}`}>Delete</button>}
            </p>
          </li>
        ))}
      </ol>
      {banner && <div className="mt-2"><ErrorBanner>{banner}</ErrorBanner></div>}
      {reporting && (
        <form className="mt-3 space-y-2 rounded-lg border border-line p-3" aria-label="Report message" onSubmit={(e) => { e.preventDefault(); const r = validate(reportInputSchema, { target_type: "message", target_id: reporting.id, reason }); if (r.data) rep.mutate({ mid: reporting.id, reason: r.data.reason }); else setBanner(r.errors?.reason ?? "Say what is wrong"); }}>
          <Field label={`Why are you reporting ${reporting.sender_name}'s message?`} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={500} />
          <div className="flex gap-2"><Button type="submit" disabled={rep.isPending}>Send report</Button><Button type="button" variant="secondary" onClick={() => setReporting(null)}>Cancel</Button></div>
        </form>
      )}
      {closed ? (
        <p className="mt-3 text-sm text-ink-muted">This room is closed. You can read the history but not post.</p>
      ) : (
        <form onSubmit={submit} noValidate className="mt-3 flex items-end gap-2" aria-label="Send a message">
          <div className="flex-1"><Field label="Message" value={text} onChange={(e) => setText(e.target.value)} error={error ?? undefined} maxLength={2000} autoComplete="off" /></div>
          <Button type="submit" disabled={send.isPending}>Send</Button>
        </form>
      )}
    </Card>
  );
}

// ---------------------------------------------------------------- tasks

function TasksPanel({ id, me, role, members, closed }: { id: string; me: string; role: Role; members: Member[]; closed: boolean }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.tasks(id), queryFn: ({ signal }) => api.listTasks(id, signal) });
  const [title, setTitle] = useState("");
  const [assignee, setAssignee] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [banner, setBanner] = useState<string | null>(null);
  const refresh = () => void qc.invalidateQueries({ queryKey: keys.tasks(id) });
  const create = useMutation({ mutationFn: api.createTask.bind(null, id), onSuccess: () => { setTitle(""); setBanner(null); refresh(); }, onError: (e) => setBanner(describeError(e).banner) });
  const patch = useMutation({ mutationFn: (a: { tid: string; body: Record<string, unknown> }) => api.patchTask(id, a.tid, a.body), onSuccess: () => { setBanner(null); refresh(); }, onError: (e) => setBanner(describeError(e).banner) });
  const del = useMutation({ mutationFn: (tid: string) => api.deleteTask(id, tid), onSuccess: refresh, onError: (e) => setBanner(describeError(e).banner) });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r = validate(taskInputSchema, { title, assigned_to: assignee || null });
    setError(r.errors?.title ?? null);
    if (r.data) create.mutate(r.data);
  };
  const tasks: RoomTask[] = q.data?.items ?? [];
  return (
    <Card>
      <h2 className="text-lg font-semibold">Shared tasks</h2>
      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      {q.data && tasks.length === 0 && <p className="text-sm text-ink-muted">No tasks yet.</p>}
      <ul className="space-y-2">
        {tasks.map((t) => {
          const mine = t.created_by === me;
          return (
            <li key={t.id} className="flex flex-wrap items-center gap-2 rounded-lg bg-canvas px-3 py-2 text-sm">
              <input type="checkbox" checked={t.status === "done"} disabled={closed} aria-label={`Mark "${t.title}" ${t.status === "done" ? "not done" : "done"}`} onChange={() => patch.mutate({ tid: t.id, body: { status: t.status === "done" ? "todo" : "done" } })} />
              <span className={`flex-1 ${t.status === "done" ? "text-ink-muted line-through" : ""}`}>{t.title}</span>
              <span className="text-xs text-ink-muted">{t.assignee_name ? `→ ${t.assignee_name}` : "unassigned"}</span>
              {!closed && !t.assigned_to && <button className="text-xs underline" onClick={() => patch.mutate({ tid: t.id, body: { assigned_to: me } })} aria-label={`Take "${t.title}"`}>Take</button>}
              {!closed && t.assigned_to === me && <button className="text-xs underline" onClick={() => patch.mutate({ tid: t.id, body: { assigned_to: null } })} aria-label={`Drop "${t.title}"`}>Drop</button>}
              {!closed && (mine || isMod(role)) && <button className="text-xs underline" onClick={() => del.mutate(t.id)} aria-label={`Delete task "${t.title}"`}>Delete</button>}
            </li>
          );
        })}
      </ul>
      {!closed && (
        <form onSubmit={submit} noValidate className="mt-3 space-y-2" aria-label="Add a task">
          <Field label="New task" value={title} onChange={(e) => setTitle(e.target.value)} error={error ?? undefined} maxLength={200} />
          <Select label="Assign to" value={assignee} onChange={(e) => setAssignee(e.target.value)}>
            <option value="">Nobody yet</option>
            {members.map((m) => <option key={m.user_id} value={m.user_id}>{m.display_name}</option>)}
          </Select>
          <Button type="submit" disabled={create.isPending}>Add task</Button>
        </form>
      )}
    </Card>
  );
}

// ---------------------------------------------------------------- members

function MembersPanel({ id, me, role, members, closed }: { id: string; me: string; role: Role; members: Member[]; closed: boolean }) {
  const qc = useQueryClient();
  const [banner, setBanner] = useState<string | null>(null);
  const done = () => { setBanner(null); void qc.invalidateQueries({ queryKey: ["rooms", id] }); };
  const fail = (e: unknown) => setBanner(describeError(e).banner);
  const remove = useMutation({ mutationFn: (uid: string) => api.removeMember(id, uid), onSuccess: done, onError: fail });
  const promote = useMutation({ mutationFn: (a: { uid: string; role: "moderator" | "member" }) => api.setRole(id, a.uid, a.role), onSuccess: done, onError: fail });
  const block = useMutation({ mutationFn: (uid: string) => api.blockUser(uid), onSuccess: () => { setBanner("Blocked. Their messages are now hidden from you."); void qc.invalidateQueries({ queryKey: keys.messages(id) }); void qc.invalidateQueries({ queryKey: keys.blocks }); }, onError: fail });
  const blocks = useQuery({ queryKey: keys.blocks, queryFn: ({ signal }) => api.listBlocks(signal) });
  const unblock = useMutation({ mutationFn: (uid: string) => api.unblockUser(uid), onSuccess: () => { void qc.invalidateQueries({ queryKey: keys.blocks }); void qc.invalidateQueries({ queryKey: keys.messages(id) }); } });
  const blocked = new Set((blocks.data?.items ?? []).map((b) => b.id));
  return (
    <Card>
      <h2 className="text-lg font-semibold">Members ({members.length})</h2>
      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      <ul className="space-y-2">
        {members.map((m) => (
          <li key={m.user_id} className="flex flex-wrap items-center gap-2 text-sm">
            <span className={`inline-block h-2 w-2 rounded-full ${m.online ? "bg-ok" : "bg-line"}`} aria-hidden="true" />
            <span className="flex-1">{m.display_name}{m.user_id === me ? " (you)" : ""} <span className="text-xs text-ink-muted">{m.role}{m.online ? " · online" : ""}</span></span>
            {m.user_id !== me && (blocked.has(m.user_id)
              ? <button className="text-xs underline" onClick={() => unblock.mutate(m.user_id)} aria-label={`Unblock ${m.display_name}`}>Unblock</button>
              : <button className="text-xs underline" onClick={() => block.mutate(m.user_id)} aria-label={`Block ${m.display_name}`}>Block</button>)}
            {!closed && role === "owner" && m.role !== "owner" && (
              <button className="text-xs underline" onClick={() => promote.mutate({ uid: m.user_id, role: m.role === "moderator" ? "member" : "moderator" })} aria-label={`${m.role === "moderator" ? "Remove moderator from" : "Make moderator"} ${m.display_name}`}>{m.role === "moderator" ? "Demote" : "Make moderator"}</button>
            )}
            {!closed && isMod(role) && m.user_id !== me && m.role !== "owner" && (role === "owner" || m.role === "member") && (
              <button className="text-xs text-danger underline" onClick={() => window.confirm(`Remove ${m.display_name} from this room? They will not be able to rejoin on their own.`) && remove.mutate(m.user_id)} aria-label={`Remove ${m.display_name}`}>Remove</button>
            )}
          </li>
        ))}
      </ul>
    </Card>
  );
}

// ---------------------------------------------------------------- resources

function ResourcesPanel({ id, me, role, closed }: { id: string; me: string; role: Role; closed: boolean }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: keys.resources(id), queryFn: ({ signal }) => api.listResources(id, signal) });
  const [v, setV] = useState({ title: "", url: "" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const refresh = () => void qc.invalidateQueries({ queryKey: keys.resources(id) });
  const add = useMutation({ mutationFn: (b: { title: string; url: string }) => api.addResource(id, b), onSuccess: () => { setV({ title: "", url: "" }); setBanner(null); refresh(); }, onError: (e) => { const d = describeError(e); setErrors(d.fields); setBanner(d.banner); } });
  const del = useMutation({ mutationFn: (rid: string) => api.deleteResource(id, rid), onSuccess: refresh, onError: (e) => setBanner(describeError(e).banner) });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const r = validate(resourceInputSchema, v);
    setErrors(r.errors ?? {});
    if (r.data) add.mutate(r.data);
  };
  const items: RoomResource[] = q.data?.items ?? [];
  return (
    <Card>
      <h2 className="text-lg font-semibold">Shared links</h2>
      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      {q.data && items.length === 0 && <p className="text-sm text-ink-muted">No links yet.</p>}
      <ul className="space-y-1 text-sm">
        {items.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center gap-2">
            <a href={r.url} target="_blank" rel="noopener noreferrer nofollow" className="font-medium text-brand-700 underline">{r.title}</a>
            <span className="text-xs text-ink-muted">added by {r.added_by_name}</span>
            {!closed && (r.added_by === me || isMod(role)) && <button className="text-xs underline" onClick={() => del.mutate(r.id)} aria-label={`Remove link ${r.title}`}>Remove</button>}
          </li>
        ))}
      </ul>
      {!closed && (
        <form onSubmit={submit} noValidate className="mt-3 space-y-2" aria-label="Add a link">
          <Field label="Link title" value={v.title} onChange={(e) => setV({ ...v, title: e.target.value })} error={errors.title} maxLength={200} />
          <Field label="Link (https://…)" value={v.url} onChange={(e) => setV({ ...v, url: e.target.value })} error={errors.url} maxLength={2048} />
          <Button type="submit" disabled={add.isPending}>Add link</Button>
        </form>
      )}
    </Card>
  );
}

// ---------------------------------------------------------------- manage

function ManagePanel({ detail }: { detail: RoomDetail }) {
  const { room } = detail;
  const nav = useNavigate();
  const qc = useQueryClient();
  const [banner, setBanner] = useState<string | null>(null);
  const [edit, setEdit] = useState({ title: room.title, goal: room.goal, subject_label: room.subject_label, visibility: room.visibility as string });
  const [errors, setErrors] = useState<FieldErrors>({});
  const fail = (e: unknown) => setBanner(describeError(e).banner);
  const left = () => { void qc.invalidateQueries({ queryKey: ["rooms"] }); nav("/rooms"); };
  const leave = useMutation({ mutationFn: () => api.leaveRoom(room.id), onSuccess: left, onError: fail });
  const close = useMutation({ mutationFn: () => api.closeRoom(room.id), onSuccess: () => void qc.invalidateQueries({ queryKey: ["rooms"] }), onError: fail });
  const code = useMutation({ mutationFn: () => api.newInviteCode(room.id), onSuccess: () => void qc.invalidateQueries({ queryKey: keys.detail(room.id) }), onError: fail });
  const save = useMutation({ mutationFn: (b: ReturnType<typeof roomInputSchema.parse>) => api.updateRoom(room.id, b), onSuccess: () => { setBanner(null); void qc.invalidateQueries({ queryKey: keys.detail(room.id) }); }, onError: (e) => { const d = describeError(e); setErrors(d.fields); setBanner(d.banner); } });
  const reports = useQuery({ queryKey: keys.reports(room.id), queryFn: ({ signal }) => api.listReports(room.id, signal), enabled: isMod(room.my_role) });
  const [reportRoom, setReportRoom] = useState(false);
  const [reason, setReason] = useState("");
  const rep = useMutation({ mutationFn: (r: string) => api.report(room.id, { target_type: "room", target_id: null, reason: r }), onSuccess: () => { setReportRoom(false); setReason(""); setBanner("Thanks. The room's moderators will see your report."); }, onError: fail });
  const closed = room.status === "closed";
  return (
    <Card>
      <h2 className="text-lg font-semibold">Room settings</h2>
      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      {room.invite_code && (
        <div className="mb-3 text-sm">
          <p>Invite code: <code className="rounded bg-canvas px-2 py-1 font-mono text-base tracking-widest" aria-label="Invite code">{room.invite_code}</code></p>
          <p className="text-xs text-ink-muted">Anyone with this code can join. Make a new code if it leaks; the old one stops working.</p>
          {!closed && <Button variant="secondary" className="mt-1" onClick={() => code.mutate()} disabled={code.isPending}>Make a new code</Button>}
        </div>
      )}
      {isMod(room.my_role) && !closed && (
        <form className="mb-3 space-y-2" aria-label="Edit room" onSubmit={(e) => { e.preventDefault(); const r = validate(roomInputSchema, edit); setErrors(r.errors ?? {}); if (r.data) save.mutate(r.data); }}>
          <Field label="Room title" value={edit.title} onChange={(e) => setEdit({ ...edit, title: e.target.value })} error={errors.title} maxLength={100} />
          <Field label="Goal" value={edit.goal} onChange={(e) => setEdit({ ...edit, goal: e.target.value })} error={errors.goal} maxLength={500} />
          <Select label="Who can find it" value={edit.visibility} disabled={room.my_role !== "owner"} onChange={(e) => setEdit({ ...edit, visibility: e.target.value })}>
            <option value="private">Private</option>
            <option value="discoverable">Discoverable</option>
          </Select>
          <Button type="submit" variant="secondary" disabled={save.isPending}>Save changes</Button>
        </form>
      )}
      <div className="flex flex-wrap gap-2">
        {room.my_role !== "owner" && <Button variant="secondary" onClick={() => leave.mutate()} disabled={leave.isPending}>Leave room</Button>}
        {room.my_role === "owner" && !closed && <Button variant="secondary" onClick={() => window.confirm("Close this room for everyone? Members can still read the history, but nobody can post.") && close.mutate()}>Close room</Button>}
        {!reportRoom && <Button variant="secondary" onClick={() => setReportRoom(true)}>Report room</Button>}
      </div>
      {reportRoom && (
        <form className="mt-3 space-y-2" aria-label="Report room" onSubmit={(e) => { e.preventDefault(); const r = validate(reportInputSchema, { target_type: "room", target_id: null, reason }); if (r.data) rep.mutate(r.data.reason); else setBanner(r.errors?.reason ?? "Say what is wrong"); }}>
          <Field label="What is wrong with this room?" value={reason} onChange={(e) => setReason(e.target.value)} maxLength={500} />
          <Button type="submit" disabled={rep.isPending}>Send report</Button>
        </form>
      )}
      {isMod(room.my_role) && (
        <div className="mt-4">
          <h3 className="text-sm font-semibold">Reports ({reports.data?.items.length ?? 0})</h3>
          <p className="text-xs text-ink-muted">CampusOS has no platform-wide moderators yet: reports go to this room's owner and moderators.</p>
          <ul className="mt-1 space-y-1 text-sm">
            {reports.data?.items.map((r) => <li key={r.id}>{r.reporter_name} reported a {r.target_type}: {r.reason}</li>)}
          </ul>
        </div>
      )}
    </Card>
  );
}

// ---------------------------------------------------------------- page

const STATUS_TEXT = { connecting: "Connecting…", live: "Live", reconnecting: "Reconnecting…", closed: "Disconnected" } as const;

export function RoomPage() {
  const { id = "" } = useParams();
  const nav = useNavigate();
  const profile = useQuery({ queryKey: ["profile"], queryFn: ({ signal }) => fetchProfile(signal) });
  const q = useQuery({ queryKey: keys.detail(id), queryFn: ({ signal }) => api.getRoom(id, signal), retry: false });
  const startSeq = q.data ? q.data.room.last_seq : null;
  const status = useRoomLive(id, startSeq, () => nav("/rooms"));
  const me = profile.data?.user.id ?? "";

  if (q.isPending) return <main className="mx-auto max-w-4xl px-4 py-8" role="status">Loading room…</main>;
  if (q.isError || !q.data)
    return (
      <main className="mx-auto max-w-4xl px-4 py-8">
        <ErrorBanner>This room does not exist, or you are not a member of it.</ErrorBanner>
        <Link to="/rooms" className="mt-3 inline-block text-sm font-medium text-brand-700 underline">← Back to rooms</Link>
      </main>
    );
  const d = q.data;
  const { room } = d;
  const closed = room.status === "closed";
  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-7">
      <Link to="/rooms" className="text-sm font-bold text-brand">← Study Rooms</Link>
      <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-3xl font-extrabold tracking-tight">{room.title}</h1>
        <span role="status" className={`rounded-full px-3 py-1 text-xs font-semibold ${status === "live" ? "bg-ok-bg text-ok" : "bg-warn-bg text-warn"}`}>{closed ? "Room closed" : STATUS_TEXT[status]}</span>
      </div>
      {room.goal && <p className="mt-1 text-sm">Goal: {room.goal}</p>}
      <p className="text-sm text-ink-muted">{room.subject_label ? `${room.subject_label} · ` : ""}{room.visibility === "private" ? "Private" : "Discoverable"} · started by {room.owner.display_name}</p>
      {status === "reconnecting" && <p className="mt-2 text-sm text-ink-muted">Connection lost. Reconnecting; anything you missed will appear automatically.</p>}
      <div className="mt-5 grid gap-4 lg:grid-cols-3">
        <div className="space-y-4 lg:col-span-2">
          <TimerPanel id={id} timer={d.timer} role={room.my_role} closed={closed} />
          <ChatPanel id={id} me={me} role={room.my_role} members={d.members} closed={closed} />
        </div>
        <div className="space-y-4">
          <TasksPanel id={id} me={me} role={room.my_role} members={d.members} closed={closed} />
          <MembersPanel id={id} me={me} role={room.my_role} members={d.members} closed={closed} />
          <ResourcesPanel id={id} me={me} role={room.my_role} closed={closed} />
          <ManagePanel detail={d} />
        </div>
      </div>
      {!closed && d.members.length === 1 && <div className="mt-4"><EmptyState>You are the only one here. Share the invite code or make the room discoverable.</EmptyState></div>}
    </main>
  );
}
