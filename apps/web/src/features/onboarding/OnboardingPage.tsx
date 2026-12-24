import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { isValidAcademicYear, suggestAcademicYear, type Profile, type Taxonomy } from "@campusos/api-contracts";
import { Button, ErrorBanner, Field } from "../../components/ui";
import { ApiRequestError } from "../../lib/http";
import * as api from "./catalogApi";

interface Props {
  existing: Profile["workspace"];
}

const OTHER = "__other";
const nameOk = (v: string) => v.trim().length >= 2 && v.trim().length <= 120;

function Pick({ id, label, value, onChange, children }: { id: string; label: string; value: string; onChange: (v: string) => void; children: React.ReactNode }) {
  return (
    <div>
      <label htmlFor={id} className="block text-sm font-medium">
        {label}
      </label>
      <select id={id} value={value} onChange={(e) => onChange(e.target.value)} className="mt-1 block w-full rounded-lg border border-line bg-surface px-3 py-2 text-sm">
        {children}
      </select>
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
  // Programme and branch are chosen from the curated list or typed as "Other"; they are turned into the
  // workspace's programme and department when saving.
  const [level, setLevel] = useState("");
  const [degree, setDegree] = useState(existing?.programme?.name ?? "");
  const [degreeOther, setDegreeOther] = useState("");
  const [branch, setBranch] = useState(existing?.department?.name ?? "");
  const [branchOther, setBranchOther] = useState("");
  const [semester, setSemester] = useState(String(existing?.semester ?? 1));
  const [year, setYear] = useState(existing?.academic_year ?? suggestAcademicYear());
  const [banner, setBanner] = useState<string | null>(null);
  const [customName, setCustomName] = useState("");
  const [customState, setCustomState] = useState("");
  const [addingUni, setAddingUni] = useState(false);

  useEffect(() => {
    const t = setTimeout(() => setDebounced(query.trim()), 250);
    return () => clearTimeout(t);
  }, [query]);

  const [country, setCountry] = useState("");
  const [state, setState] = useState("");
  const countries = useQuery({ queryKey: ["countries"], queryFn: api.listCountries, staleTime: Infinity });
  const states = useQuery({ queryKey: ["states", country], queryFn: () => api.listStates(country), enabled: !!country, staleTime: Infinity });
  const universities = useQuery({
    queryKey: ["universities", debounced, country, state],
    queryFn: ({ signal }) => api.searchUniversities({ q: debounced, country, state }, signal),
    enabled: !uniId,
  });
  const uniList = universities.data?.items;
  const taxonomy = useQuery({ queryKey: ["taxonomy"], queryFn: api.getTaxonomy, staleTime: Infinity });
  const tax: Taxonomy | undefined = taxonomy.data;
  const levelObj = tax?.levels.find((l) => l.key === level);
  const known = (name: string) => !!tax?.levels.some((l) => l.programmes.some((p) => p.name === name));
  const degreeIsOther = degree === OTHER || (!!degree && !!tax && !known(degree));
  const degreeName = degree === OTHER ? degreeOther.trim() : degree;
  const group = tax?.levels.flatMap((l) => l.programmes).find((p) => p.name === degreeName)?.group ?? "";
  const branchList = (group && tax?.groups[group]) || [];
  const branchIsOther = branch === OTHER || (!!branch && !branchList.includes(branch));
  const branchName = branch === OTHER ? branchOther.trim() : branch;

  const save = useMutation({
    mutationFn: async () => {
      let department_id: string | null = null;
      let programme_id: string | null = null;
      if (degreeName || branchName) {
        const dept = await api.createDepartment(uniId, branchName || "General");
        department_id = dept.id;
        if (degreeName) programme_id = (await api.createProgramme(dept.id, degreeName)).id;
      }
      return api.saveWorkspace({ university_id: uniId, department_id, programme_id, semester: semesterNum, academic_year: year });
    },
    onSuccess: async (profile) => {
      queryClient.setQueryData(["profile"], profile);
      navigate("/", { replace: true });
    },
    onError: (e) => setBanner(e instanceof ApiRequestError ? (Object.values(e.fields)[0] ?? e.message) : "Could not save. Please try again."),
  });

  const semesterNum = Number(semester);
  const yearOk = isValidAcademicYear(year);
  const semOk = Number.isInteger(semesterNum) && semesterNum >= 1 && semesterNum <= 24;
  const otherOk = (degree !== OTHER || nameOk(degreeOther)) && (branch !== OTHER || nameOk(branchOther));
  const canSave = !!uniId && yearOk && semOk && otherOk && !save.isPending;

  function chooseUniversity(id: string, name: string) {
    setUniId(id);
    setUniName(name);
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
          save.mutate();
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
              <div className="grid gap-3 sm:grid-cols-2">
                <Pick id="pick-country" label="Country" value={country} onChange={(v) => { setCountry(v); setState(""); }}>
                  <option value="">Any country</option>
                  {countries.data?.map((c) => (
                    <option key={c.name} value={c.name}>
                      {c.name} ({c.count})
                    </option>
                  ))}
                </Pick>
                {country && (states.data?.length ?? 0) > 0 && (
                  <Pick id="pick-state" label="State / region" value={state} onChange={setState}>
                    <option value="">All states</option>
                    {states.data?.map((st) => (
                      <option key={st.name} value={st.name}>
                        {st.name} ({st.count})
                      </option>
                    ))}
                  </Pick>
                )}
              </div>
              <Field label={country ? "Filter by name" : "Search for your university"} value={query} onChange={(e) => setQuery(e.target.value)} placeholder="e.g. Graphic Era" />
              {universities.isError && <ErrorBanner>Could not load universities.</ErrorBanner>}
              <ul aria-label="Matching universities" className="divide-y divide-line rounded-lg border border-line">
                {uniList?.map((u) => (
                  <li key={u.id}>
                    <button type="button" onClick={() => chooseUniversity(u.id, u.name)} className="w-full px-3 py-2 text-left text-sm hover:bg-canvas">
                      {u.name}
                      {u.state && !state && <span className="ml-2 text-xs text-ink-muted">{u.state}</span>}
                      {state && !u.state && <span className="ml-2 text-xs text-ink-muted">state not recorded</span>}
                      {u.source === "student" && <span className="ml-2 text-xs text-ink-muted">added by a student</span>}
                    </button>
                  </li>
                ))}
                {uniList?.length === 0 && <li className="px-3 py-2 text-sm text-ink-muted">No match yet.</li>}
              </ul>
              {universities.data?.truncated && <p className="text-xs text-ink-muted">Showing the first 300. Type part of the name to narrow the list.</p>}
              <div className="rounded-lg border border-dashed border-line p-3">
                <p className="text-sm font-medium">My university is not in this list</p>
                <p className="mt-0.5 text-xs text-ink-muted">Private and deemed universities included. Just type its full name and save it; no search needed.</p>
                <div className="mt-2 grid gap-2 sm:grid-cols-2">
                  <Field label="Your university's name" value={customName} onChange={(e) => setCustomName(e.target.value)} placeholder="e.g. Graphic Era Deemed to be University" />
                  <Field label="State (optional)" value={customState} onChange={(e) => setCustomState(e.target.value)} placeholder={state || "e.g. Uttarakhand"} />
                </div>
                <Button
                  type="button"
                  variant="secondary"
                  className="mt-2"
                  disabled={customName.trim().length < 2 || addingUni}
                  onClick={async () => {
                    setAddingUni(true);
                    setBanner(null);
                    try {
                      const u = await api.createUniversity(customName.trim(), country || undefined, customState.trim() || state || undefined);
                      chooseUniversity(u.id, u.name);
                    } catch (e) {
                      setBanner(e instanceof ApiRequestError ? e.message : "Could not save your university.");
                    } finally {
                      setAddingUni(false);
                    }
                  }}
                >
                  Save my university
                </Button>
              </div>
            </div>
          )}
        </section>

        <section aria-labelledby="prog-h" className="space-y-3">
          <h2 id="prog-h" className="text-sm font-medium">
            Your course
          </h2>
          <Pick id="pick-level" label="Level" value={level} onChange={(v) => { setLevel(v); setDegree(""); setBranch(""); }}>
            <option value="">Not selected</option>
            {tax?.levels.map((l) => (
              <option key={l.key} value={l.key}>
                {l.label}
              </option>
            ))}
          </Pick>
          <Pick id="pick-programme" label="Programme" value={degreeIsOther ? OTHER : degree} onChange={(v) => { setDegree(v); setBranch(""); }}>
            <option value="">Not selected</option>
            {(levelObj?.programmes ?? []).map((p) => (
              <option key={p.name} value={p.name}>
                {p.name}
              </option>
            ))}
            {degree && !degreeIsOther && !levelObj?.programmes.some((p) => p.name === degree) && <option value={degree}>{degree}</option>}
            <option value={OTHER}>Other (type your own)</option>
          </Pick>
          {degreeIsOther && (
            <Field label="Your programme" value={degree === OTHER ? degreeOther : degree} onChange={(e) => { setDegree(OTHER); setDegreeOther(e.target.value); }} placeholder="e.g. B.Sc Aviation" />
          )}
          <Pick id="pick-branch" label="Branch / field of study" value={branchIsOther ? OTHER : branch} onChange={setBranch}>
            <option value="">Not selected</option>
            {branchList.map((b) => (
              <option key={b} value={b}>
                {b}
              </option>
            ))}
            <option value={OTHER}>Other (type your own)</option>
          </Pick>
          {branchIsOther && (
            <Field label="Your branch" value={branch === OTHER ? branchOther : branch} onChange={(e) => { setBranch(OTHER); setBranchOther(e.target.value); }} placeholder="e.g. Quantum Computing" />
          )}
          {tax && <p className="text-xs text-ink-muted">{tax.statement}</p>}
        </section>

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
