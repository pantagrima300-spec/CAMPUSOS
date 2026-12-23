import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { isValidAcademicYear, suggestAcademicYear, type Profile } from "@campusos/api-contracts";
import { Button, ErrorBanner, Field } from "../../components/ui";
import { ApiRequestError } from "../../lib/http";
import * as api from "./catalogApi";

interface Props {
  existing: Profile["workspace"];
}

/** A picker that lists existing entries and lets the student add a missing one. */
function PickerWithAdd({
  label,
  options,
  value,
  onChange,
  onAdd,
  disabled,
  loading,
  addLabel,
}: {
  label: string;
  options: { id: string; name: string }[];
  value: string;
  onChange: (id: string) => void;
  onAdd: (name: string) => Promise<{ id: string }>;
  disabled?: boolean;
  loading?: boolean;
  addLabel: string;
}) {
  const [adding, setAdding] = useState(false);
  const [name, setName] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const selectId = `pick-${label.toLowerCase().replace(/\W+/g, "-")}`;

  async function add() {
    setBusy(true);
    setErr(null);
    try {
      const created = await onAdd(name);
      onChange(created.id);
      setAdding(false);
      setName("");
    } catch (e) {
      setErr(e instanceof ApiRequestError ? (Object.values(e.fields)[0] ?? e.message) : "Could not add this entry.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <label htmlFor={selectId} className="block text-sm font-medium">
        {label}
      </label>
      <select
        id={selectId}
        value={value}
        disabled={disabled || loading}
        onChange={(e) => onChange(e.target.value)}
        className="mt-1 block w-full rounded-lg border border-line bg-surface px-3 py-2 text-sm disabled:opacity-60"
      >
        <option value="">{loading ? "Loading…" : "Not selected"}</option>
        {options.map((o) => (
          <option key={o.id} value={o.id}>
            {o.name}
          </option>
        ))}
      </select>
      {!disabled && !adding && (
        <button type="button" onClick={() => setAdding(true)} className="mt-1 text-sm font-medium text-brand-700 underline">
          {addLabel}
        </button>
      )}
      {adding && (
        <div className="mt-2 space-y-2 rounded-lg bg-canvas p-3">
          <Field label={`New ${label.toLowerCase()} name`} value={name} onChange={(e) => setName(e.target.value)} />
          {err && <ErrorBanner>{err}</ErrorBanner>}
          <div className="flex gap-2">
            <Button type="button" onClick={() => void add()} disabled={busy || name.trim().length < 2}>
              {busy ? "Adding…" : "Add"}
            </Button>
            <Button type="button" variant="secondary" onClick={() => setAdding(false)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}

export function OnboardingPage({ existing }: Props) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const [query, setQuery] = useState("");
  const [debounced, setDebounced] = useState("");
  const [uniId, setUniId] = useState(existing?.university.id ?? "");
  const [uniName, setUniName] = useState(existing?.university.name ?? "");
  const [deptId, setDeptId] = useState(existing?.department?.id ?? "");
  const [progId, setProgId] = useState(existing?.programme?.id ?? "");
  const [semester, setSemester] = useState(String(existing?.semester ?? 1));
  const [year, setYear] = useState(existing?.academic_year ?? suggestAcademicYear());
  const [banner, setBanner] = useState<string | null>(null);

  useEffect(() => {
    const t = setTimeout(() => setDebounced(query.trim()), 250);
    return () => clearTimeout(t);
  }, [query]);

  const universities = useQuery({
    queryKey: ["universities", debounced],
    queryFn: ({ signal }) => api.searchUniversities(debounced, signal),
    enabled: !uniId,
  });
  const departments = useQuery({
    queryKey: ["departments", uniId],
    queryFn: () => api.listDepartments(uniId),
    enabled: !!uniId,
  });
  const programmes = useQuery({
    queryKey: ["programmes", deptId],
    queryFn: () => api.listProgrammes(deptId),
    enabled: !!deptId,
  });

  const save = useMutation({
    mutationFn: api.saveWorkspace,
    onSuccess: async (profile) => {
      queryClient.setQueryData(["profile"], profile);
      navigate("/", { replace: true });
    },
    onError: (e) => setBanner(e instanceof ApiRequestError ? (Object.values(e.fields)[0] ?? e.message) : "Could not save. Please try again."),
  });

  const semesterNum = Number(semester);
  const yearOk = isValidAcademicYear(year);
  const semOk = Number.isInteger(semesterNum) && semesterNum >= 1 && semesterNum <= 24;
  const canSave = !!uniId && yearOk && semOk && !save.isPending;

  function chooseUniversity(id: string, name: string) {
    setUniId(id);
    setUniName(name);
    setDeptId("");
    setProgId("");
  }

  return (
    <main className="mx-auto max-w-xl px-4 py-10">
      <p className="text-sm font-semibold text-brand-700">CampusOS</p>
      <h1 className="mt-1 text-2xl font-bold tracking-tight">Set up your workspace</h1>
      <p className="mt-1 text-sm text-ink-muted">
        These details only organise <em>your</em> workspace. They are self-reported, not official university records, and you can change them any
        time.
      </p>

      <form
        className="mt-6 space-y-5 rounded-card border border-line bg-surface p-6"
        onSubmit={(e) => {
          e.preventDefault();
          setBanner(null);
          save.mutate({
            university_id: uniId,
            department_id: deptId || null,
            programme_id: progId || null,
            semester: semesterNum,
            academic_year: year,
          });
        }}
      >
        {banner && <ErrorBanner>{banner}</ErrorBanner>}

        <section aria-labelledby="uni-h">
          <h2 id="uni-h" className="text-sm font-medium">
            University
          </h2>
          {uniId ? (
            <p className="mt-1 flex items-center justify-between rounded-lg bg-brand-50 px-3 py-2 text-sm">
              <span className="font-semibold">{uniName}</span>
              <button type="button" onClick={() => chooseUniversity("", "")} className="font-medium text-brand-700 underline">
                Change
              </button>
            </p>
          ) : (
            <div className="mt-1 space-y-2">
              <Field label="Search for your university" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="e.g. Graphic Era" />
              {universities.isError && <ErrorBanner>Could not load universities.</ErrorBanner>}
              <ul aria-label="Matching universities" className="divide-y divide-line rounded-lg border border-line">
                {universities.data?.map((u) => (
                  <li key={u.id}>
                    <button type="button" onClick={() => chooseUniversity(u.id, u.name)} className="w-full px-3 py-2 text-left text-sm hover:bg-canvas">
                      {u.name}
                      {u.source === "student" && <span className="ml-2 text-xs text-ink-muted">added by a student</span>}
                    </button>
                  </li>
                ))}
                {universities.data?.length === 0 && <li className="px-3 py-2 text-sm text-ink-muted">No match yet.</li>}
              </ul>
              {debounced.length >= 2 && !universities.data?.some((u) => u.name.toLowerCase() === debounced.toLowerCase()) && (
                <Button
                  type="button"
                  variant="secondary"
                  onClick={async () => {
                    try {
                      const u = await api.createUniversity(debounced);
                      chooseUniversity(u.id, u.name);
                    } catch (e) {
                      setBanner(e instanceof ApiRequestError ? e.message : "Could not add your university.");
                    }
                  }}
                >
                  Add “{debounced}” as my university
                </Button>
              )}
            </div>
          )}
        </section>

        <PickerWithAdd
          label="Department"
          options={departments.data ?? []}
          value={deptId}
          onChange={(id) => {
            setDeptId(id);
            setProgId("");
          }}
          onAdd={(name) => api.createDepartment(uniId, name).then(async (d) => (await departments.refetch(), d))}
          disabled={!uniId}
          loading={departments.isLoading}
          addLabel="My department isn't listed"
        />

        <PickerWithAdd
          label="Programme"
          options={programmes.data ?? []}
          value={progId}
          onChange={setProgId}
          onAdd={(name) => api.createProgramme(deptId, name).then(async (p) => (await programmes.refetch(), p))}
          disabled={!deptId}
          loading={programmes.isLoading}
          addLabel="My programme isn't listed"
        />

        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            label="Current semester"
            type="number"
            min={1}
            max={24}
            value={semester}
            onChange={(e) => setSemester(e.target.value)}
            error={semOk ? undefined : "Enter a number from 1 to 24"}
          />
          <Field
            label="Academic year"
            value={year}
            onChange={(e) => setYear(e.target.value)}
            hint="Format 2025-26"
            error={yearOk ? undefined : "Use the format 2025-26"}
          />
        </div>

        <Button type="submit" disabled={!canSave} className="w-full">
          {save.isPending ? "Saving…" : "Save and continue"}
        </Button>
      </form>
    </main>
  );
}
