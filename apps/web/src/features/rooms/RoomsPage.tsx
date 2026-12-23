import { joinCodeSchema, roomInputSchema, validate, type DiscoverItem, type Room } from "@campusos/api-contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Button, Card, EmptyState, ErrorBanner, Field, PageHeader, Select } from "../../components/ui";
import { describeError, type FieldErrors } from "../../lib/forms";
import { createRoom, discover, joinByCode, joinOpen, keys, myRooms } from "./api";

function CreateForm() {
  const nav = useNavigate();
  const qc = useQueryClient();
  const [v, setV] = useState({ title: "", goal: "", subject_label: "", visibility: "private" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const create = useMutation({
    mutationFn: createRoom,
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["rooms"] });
      nav(`/rooms/${r.id}`);
    },
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      setBanner(d.banner);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setBanner(null);
    const r = validate(roomInputSchema, v);
    setErrors(r.errors ?? {});
    if (r.data) create.mutate(r.data);
  };
  const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV((p) => ({ ...p, [k]: e.target.value }));
  return (
    <Card>
      <form onSubmit={submit} noValidate className="space-y-3" aria-label="Create a room">
        <h2 className="text-lg font-semibold">Create a room</h2>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <Field label="Title" value={v.title} onChange={set("title")} error={errors.title} maxLength={100} />
        <Field label="Study goal" value={v.goal} onChange={set("goal")} error={errors.goal} hint="What do you want to get done together?" maxLength={500} />
        <Field label="Subject or topic (optional)" value={v.subject_label} onChange={set("subject_label")} error={errors.subject_label} maxLength={100} />
        <Select label="Who can find it" value={v.visibility} onChange={set("visibility")} error={errors.visibility}>
          <option value="private">Private: invite code only</option>
          <option value="discoverable">Discoverable: students at my university can join</option>
        </Select>
        <Button type="submit" disabled={create.isPending}>Create room</Button>
      </form>
    </Card>
  );
}

function JoinForm() {
  const nav = useNavigate();
  const qc = useQueryClient();
  const [code, setCode] = useState("");
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<string | null>(null);
  const join = useMutation({
    mutationFn: joinByCode,
    onSuccess: (d) => {
      void qc.invalidateQueries({ queryKey: ["rooms"] });
      nav(`/rooms/${d.room.id}`);
    },
    onError: (e) => {
      const d = describeError(e);
      setErrors(d.fields);
      // 404 for a wrong code: say so plainly without revealing whether any room exists
      setBanner(d.banner === "not found" ? "That code did not match an open room. Check it and try again." : d.banner);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setBanner(null);
    const r = validate(joinCodeSchema, { invite_code: code });
    setErrors(r.errors ?? {});
    if (r.data) join.mutate(r.data.invite_code);
  };
  return (
    <Card>
      <form onSubmit={submit} noValidate className="space-y-3" aria-label="Join with a code">
        <h2 className="text-lg font-semibold">Join with an invite code</h2>
        {banner && <ErrorBanner>{banner}</ErrorBanner>}
        <Field label="Invite code" value={code} onChange={(e) => setCode(e.target.value)} error={errors.invite_code} autoComplete="off" maxLength={20} />
        <Button type="submit" disabled={join.isPending}>Join room</Button>
      </form>
    </Card>
  );
}

function MyRooms({ rooms }: { rooms: Room[] }) {
  if (rooms.length === 0) return <EmptyState>You are not in any rooms yet. Create one, join with a code, or look at the open rooms below.</EmptyState>;
  return (
    <ul className="space-y-2">
      {rooms.map((r) => (
        <li key={r.id} className="rounded-card border border-line bg-surface px-4 py-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <Link to={`/rooms/${r.id}`} className="font-semibold text-brand-700 underline">{r.title}</Link>
              <p className="text-sm text-ink-muted">
                {r.member_count} member{r.member_count === 1 ? "" : "s"} · {r.visibility === "private" ? "Private" : "Discoverable"} · you are {r.my_role}
                {r.status === "closed" ? " · closed" : ""}
              </p>
              {r.goal && <p className="text-sm">{r.goal}</p>}
            </div>
          </div>
        </li>
      ))}
    </ul>
  );
}

function Discover() {
  const nav = useNavigate();
  const qc = useQueryClient();
  const [q, setQ] = useState("");
  const [applied, setApplied] = useState("");
  const [banner, setBanner] = useState<string | null>(null);
  const found = useQuery({ queryKey: keys.discover(applied), queryFn: ({ signal }) => discover(applied, signal) });
  const join = useMutation({
    mutationFn: (id: string) => joinOpen(id),
    onSuccess: (d) => {
      void qc.invalidateQueries({ queryKey: ["rooms"] });
      nav(`/rooms/${d.room.id}`);
    },
    onError: (e) => setBanner(describeError(e).banner),
  });
  const items: DiscoverItem[] = found.data?.items ?? [];
  return (
    <section aria-labelledby="disc-h" className="space-y-3">
      <h2 id="disc-h" className="text-lg font-semibold">Open rooms at your university</h2>
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setApplied(q.trim());
        }}
        role="search"
      >
        <div className="flex-1">
          <Field label="Search rooms" value={q} onChange={(e) => setQ(e.target.value)} maxLength={100} />
        </div>
        <Button type="submit" variant="secondary" className="self-end">Search</Button>
      </form>
      {banner && <ErrorBanner>{banner}</ErrorBanner>}
      {found.isError && <ErrorBanner>We could not load open rooms.</ErrorBanner>}
      {found.data && items.length === 0 && <EmptyState>No open rooms match. Create one and invite classmates.</EmptyState>}
      <ul className="space-y-2">
        {items.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center justify-between gap-3 rounded-card border border-line bg-surface px-4 py-3">
            <div>
              <p className="font-semibold">{r.title}</p>
              <p className="text-sm text-ink-muted">
                {r.member_count} member{r.member_count === 1 ? "" : "s"} · started by {r.owner.display_name}
                {r.subject_label ? ` · ${r.subject_label}` : ""}
              </p>
              {r.goal && <p className="text-sm">{r.goal}</p>}
            </div>
            <Button variant="secondary" onClick={() => join.mutate(r.id)} disabled={join.isPending} aria-label={`Join ${r.title}`}>Join</Button>
          </li>
        ))}
      </ul>
    </section>
  );
}

export function RoomsPage() {
  const mine = useQuery({ queryKey: keys.list, queryFn: ({ signal }) => myRooms(signal) });
  return (
    <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader eyebrow="CampusOS / Collaboration" title="Study Rooms" subtitle="A room is a shared study table: a goal, a timer everyone sees, tasks and chat. Be kind and keep it about studying; you can report or block anyone." />
      <div className="space-y-6">
        <section aria-labelledby="mine-h" className="space-y-3">
          <h2 id="mine-h" className="text-lg font-semibold">Your rooms</h2>
          {mine.isError && <ErrorBanner>We could not load your rooms.</ErrorBanner>}
          {mine.data && <MyRooms rooms={mine.data.items} />}
        </section>
        <div className="grid gap-4 md:grid-cols-2">
          <CreateForm />
          <JoinForm />
        </div>
        <Discover />
      </div>
    </main>
  );
}
