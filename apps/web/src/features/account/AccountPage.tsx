import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Button, Card, ErrorBanner, Field, PageHeader } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { useAuth } from "../auth/AuthProvider";
import { fetchProfile } from "../auth/auth";
import { changePassword, deleteAccount, exportData, updateName } from "./api";

function ProfileCard() {
  const qc = useQueryClient();
  const profile = useQuery({ queryKey: ["profile"], queryFn: ({ signal }) => fetchProfile(signal) });
  const [name, setName] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const save = useMutation({
    mutationFn: updateName,
    onSuccess: () => {
      setSaved(true);
      setName(null);
      void qc.invalidateQueries({ queryKey: ["profile"] });
    },
  });
  const current = profile.data?.user.display_name ?? "";
  const value = name ?? current;
  const fe = describeError(save.error).fields;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setSaved(false);
    if (value.trim() !== "") save.mutate(value.trim());
  };
  return (
    <Card className="space-y-3">
      <h2 className="text-lg font-extrabold">Your profile</h2>
      <form onSubmit={submit} noValidate className="space-y-2">
        <Field label="Name" value={value} maxLength={80} autoComplete="name" error={fe.display_name} onChange={(e) => { setName(e.target.value); setSaved(false); }} />
        <p className="text-sm text-ink-muted">Email: {profile.data?.user.email ?? "..."} (changing your email is not available yet).</p>
        {save.error && !fe.display_name && <ErrorBanner>{describeError(save.error).banner}</ErrorBanner>}
        {saved && <p role="status" className="rounded-lg bg-ok-bg px-3 py-2 text-sm font-medium text-ok">Name saved.</p>}
        <Button type="submit" disabled={save.isPending || value.trim() === "" || value.trim() === current}>Save name</Button>
      </form>
    </Card>
  );
}

function PasswordCard() {
  const [cur, setCur] = useState("");
  const [next, setNext] = useState("");
  const [done, setDone] = useState(false);
  const change = useMutation({
    mutationFn: () => changePassword(cur, next),
    onSuccess: () => {
      setCur("");
      setNext("");
      setDone(true);
    },
  });
  const fe = describeError(change.error).fields;
  return (
    <Card className="space-y-3">
      <h2 className="text-lg font-extrabold">Change password</h2>
      <form
        noValidate
        className="space-y-2"
        onSubmit={(e) => {
          e.preventDefault();
          setDone(false);
          change.mutate();
        }}
      >
        <Field label="Current password" type="password" autoComplete="current-password" value={cur} error={fe.current_password} onChange={(e) => setCur(e.target.value)} />
        <Field label="New password" type="password" autoComplete="new-password" value={next} error={fe.new_password} onChange={(e) => setNext(e.target.value)} />
        <p className="text-sm text-ink-muted">At least 8 characters. Other devices will be signed out.</p>
        {change.error && !fe.current_password && !fe.new_password && <ErrorBanner>{describeError(change.error).banner}</ErrorBanner>}
        {done && <p role="status" className="rounded-lg bg-ok-bg px-3 py-2 text-sm font-medium text-ok">Password changed.</p>}
        <Button type="submit" disabled={change.isPending || cur === "" || next === ""}>{change.isPending ? "Saving..." : "Change password"}</Button>
      </form>
    </Card>
  );
}

export function AccountPage() {
  const { signOut } = useAuth();
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [done, setDone] = useState<string | null>(null);

  const download = useMutation({
    mutationFn: async () => {
      const blob = await exportData();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `campusos-export-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
    },
  });
  const remove = useMutation({
    mutationFn: () => deleteAccount(password),
    onSuccess: (r) => setDone(r.statement),
  });
  const fe = describeError(remove.error).fields;

  if (done) {
    return (
      <div className="space-y-4">
        <PageHeader title="Account deleted" />
        <Card className="space-y-3">
          <p className="text-sm">{done}</p>
          <Button onClick={() => void signOut()}>Continue</Button>
        </Card>
      </div>
    );
  }
  return (
    <main className="mx-auto max-w-6xl space-y-4 px-4 py-6 sm:px-6 lg:px-7">
      <PageHeader eyebrow="CampusOS / Account" title="Account" subtitle="Your name and password, a copy of your data, or deleting your account." />

      <ProfileCard />
      <PasswordCard />

      <Card className="space-y-3">
        <h2 className="text-lg font-extrabold">Download your data</h2>
        <p className="text-sm text-ink-muted">
          A JSON file with your own study data: subjects, topics, questions and answers, documents you uploaded, goals, and the messages you wrote in study rooms. It leaves out your password,
          sign-in tokens, other people's messages and computed embeddings.
        </p>
        {download.error && <ErrorBanner>{describeError(download.error).banner}</ErrorBanner>}
        <Button variant="secondary" disabled={download.isPending} onClick={() => download.mutate()}>
          {download.isPending ? "Preparing…" : "Download my data"}
        </Button>
      </Card>

      <Card className="space-y-3">
        <h2 className="text-lg font-extrabold text-danger">Delete my account</h2>
        <p className="text-sm">This permanently deletes your account and everything you entered. It cannot be undone, so download your data first if you want a copy.</p>
        <ul className="list-disc space-y-1 pl-5 text-sm text-ink-muted">
          <li>Study rooms you own with other members pass to the member who has been there longest. Rooms where you are alone are deleted.</li>
          <li>Messages you wrote in rooms stay for the other members, without your name.</li>
          <li>Universities or departments you added for others stay, with you removed as the author.</li>
          <li>Backups made earlier expire on their normal schedule.</li>
        </ul>
        {!confirm ? (
          <Button variant="secondary" onClick={() => setConfirm(true)}>I want to delete my account</Button>
        ) : (
          <form
            className="space-y-2"
            onSubmit={(e) => {
              e.preventDefault();
              remove.mutate();
            }}
          >
            <Field label="Enter your password to confirm" type="password" autoComplete="current-password" value={password} error={fe.password} onChange={(e) => setPassword(e.target.value)} />
            {remove.error && !fe.password && <ErrorBanner>{describeError(remove.error).banner}</ErrorBanner>}
            <div className="flex gap-2">
              <Button type="submit" disabled={remove.isPending || password === ""}>{remove.isPending ? "Deleting…" : "Permanently delete my account"}</Button>
              <Button type="button" variant="secondary" onClick={() => { setConfirm(false); setPassword(""); }}>Cancel</Button>
            </div>
          </form>
        )}
      </Card>
    </main>
  );
}
