import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { Button, Card, ErrorBanner, Field, PageHeader } from "../../components/ui";
import { describeError } from "../../lib/forms";
import { useAuth } from "../auth/AuthProvider";
import { deleteAccount, exportData } from "./api";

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
      <PageHeader eyebrow="CampusOS / Account" title="Your data" subtitle="Take a copy of what CampusOS holds about you, or delete it." />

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
