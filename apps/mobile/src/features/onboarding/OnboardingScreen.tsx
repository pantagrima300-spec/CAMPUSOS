import { isValidAcademicYear, suggestAcademicYear, type Department, type Programme, type University } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useCallback, useEffect, useState } from "react";
import { Pressable, Text, View } from "react-native";
import { Button, Card, ErrorBanner, Heading, LinkButton, OptionList, Screen, TextField } from "../../components/ui";
import { ApiRequestError } from "../../lib/http";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useProfile } from "../profile/ProfileProvider";
import * as api from "./catalogApi";

function messageOf(e: unknown, fallback: string): string {
  if (e instanceof ApiRequestError) return Object.values(e.fields)[0] ?? e.message;
  return fallback;
}

/** Inline "add a missing entry" control used for departments and programmes. */
function AddEntry({ noun, onAdd }: { noun: string; onAdd: (name: string) => Promise<void> }) {
  const styles = useStyles();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (!open) return <LinkButton title={`My ${noun} isn't listed`} onPress={() => setOpen(true)} />;
  return (
    <View style={styles.addBox}>
      <TextField label={`New ${noun} name`} value={name} onChangeText={setName} />
      {err && <ErrorBanner message={err} />}
      <View style={styles.row}>
        <View style={styles.flex}>
          <Button
            title="Add"
            loading={busy}
            disabled={name.trim().length < 2}
            onPress={() => {
              setBusy(true);
              setErr(null);
              onAdd(name)
                .then(() => {
                  setOpen(false);
                  setName("");
                })
                .catch((e: unknown) => setErr(messageOf(e, `Could not add this ${noun}.`)))
                .finally(() => setBusy(false));
            }}
          />
        </View>
        <View style={styles.flex}>
          <Button title="Cancel" variant="secondary" onPress={() => setOpen(false)} />
        </View>
      </View>
    </View>
  );
}

export function OnboardingScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Onboarding">) {
  const styles = useStyles();
  const { profile, setProfile } = useProfile();
  const existing = profile?.workspace ?? null;

  const [query, setQuery] = useState("");
  const [debounced, setDebounced] = useState("");
  const [unis, setUnis] = useState<University[] | null>(null);
  const [uniId, setUniId] = useState(existing?.university.id ?? "");
  const [uniName, setUniName] = useState(existing?.university.name ?? "");
  const [depts, setDepts] = useState<Department[]>([]);
  const [deptId, setDeptId] = useState(existing?.department?.id ?? "");
  const [progs, setProgs] = useState<Programme[]>([]);
  const [progId, setProgId] = useState(existing?.programme?.id ?? "");
  const [semester, setSemester] = useState(String(existing?.semester ?? 1));
  const [year, setYear] = useState(existing?.academic_year ?? suggestAcademicYear());
  const [banner, setBanner] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    const t = setTimeout(() => setDebounced(query.trim()), 250);
    return () => clearTimeout(t);
  }, [query]);

  useEffect(() => {
    if (uniId) return;
    const ctrl = new AbortController();
    api
      .searchUniversities(debounced, ctrl.signal)
      .then(setUnis)
      .catch((e: unknown) => !ctrl.signal.aborted && setBanner(messageOf(e, "Could not load universities.")));
    return () => ctrl.abort();
  }, [debounced, uniId]);

  const loadDepts = useCallback(async (id: string) => setDepts(id ? await api.listDepartments(id) : []), []);
  const loadProgs = useCallback(async (id: string) => setProgs(id ? await api.listProgrammes(id) : []), []);

  useEffect(() => {
    loadDepts(uniId).catch((e: unknown) => setBanner(messageOf(e, "Could not load departments.")));
  }, [uniId, loadDepts]);
  useEffect(() => {
    loadProgs(deptId).catch((e: unknown) => setBanner(messageOf(e, "Could not load programmes.")));
  }, [deptId, loadProgs]);

  const semesterNum = Number(semester);
  const semOk = Number.isInteger(semesterNum) && semesterNum >= 1 && semesterNum <= 24;
  const yearOk = isValidAcademicYear(year);
  const canSave = !!uniId && semOk && yearOk;

  function chooseUniversity(id: string, name: string) {
    setUniId(id);
    setUniName(name);
    setDeptId("");
    setProgId("");
    setBanner(null);
  }

  async function save() {
    setBanner(null);
    setSaving(true);
    try {
      const p = await api.saveWorkspace({
        university_id: uniId,
        department_id: deptId || null,
        programme_id: progId || null,
        semester: semesterNum,
        academic_year: year,
      });
      setProfile(p); // first-time setup: navigator swaps to the dashboard automatically
      if (navigation.canGoBack()) navigation.goBack(); // editing from the dashboard
    } catch (e) {
      setBanner(messageOf(e, "Could not save. Please try again."));
      setSaving(false);
    }
  }

  const exactMatch = unis?.some((u) => u.name.toLowerCase() === debounced.toLowerCase());

  return (
    <Screen>
      <Heading
        eyebrow="CampusOS"
        title="Set up your workspace"
        subtitle="These details only organise your workspace. They are self-reported, not official university records, and you can change them any time."
      />
      <Card>
        {banner && <ErrorBanner message={banner} />}

        <Text style={styles.label}>University</Text>
        {uniId ? (
          <View style={styles.chosen}>
            <Text style={styles.chosenText}>{uniName}</Text>
            <LinkButton title="Change" onPress={() => chooseUniversity("", "")} />
          </View>
        ) : (
          <View style={styles.gap}>
            <TextField label="Search for your university" value={query} onChangeText={setQuery} placeholder="e.g. Graphic Era" autoCorrect={false} />
            {unis?.map((u) => (
              <Pressable key={u.id} accessibilityRole="button" onPress={() => chooseUniversity(u.id, u.name)} style={styles.result}>
                <Text style={styles.resultText}>{u.name}</Text>
                {u.source === "student" && <Text style={styles.small}>added by a student</Text>}
              </Pressable>
            ))}
            {unis?.length === 0 && <Text style={styles.small}>No match yet.</Text>}
            {debounced.length >= 2 && unis && !exactMatch && (
              <Button
                variant="secondary"
                title={`Add “${debounced}” as my university`}
                onPress={() => {
                  api
                    .createUniversity(debounced)
                    .then((u) => chooseUniversity(u.id, u.name))
                    .catch((e: unknown) => setBanner(messageOf(e, "Could not add your university.")));
                }}
              />
            )}
          </View>
        )}

        {!!uniId && (
          <>
            <OptionList label="Department" options={depts} value={deptId} onChange={(id) => { setDeptId(id); setProgId(""); }} emptyText="No departments yet." />
            <AddEntry
              noun="department"
              onAdd={async (name) => {
                const d = await api.createDepartment(uniId, name);
                await loadDepts(uniId);
                setDeptId(d.id);
                setProgId("");
              }}
            />
          </>
        )}

        {!!deptId && (
          <>
            <OptionList label="Programme" options={progs} value={progId} onChange={setProgId} emptyText="No programmes yet." />
            <AddEntry
              noun="programme"
              onAdd={async (name) => {
                const p = await api.createProgramme(deptId, name);
                await loadProgs(deptId);
                setProgId(p.id);
              }}
            />
          </>
        )}

        <TextField label="Current semester" value={semester} onChangeText={setSemester} keyboardType="number-pad" error={semOk ? undefined : "Enter a number from 1 to 24"} />
        <TextField label="Academic year" value={year} onChangeText={setYear} hint="Format 2025-26" autoCapitalize="none" error={yearOk ? undefined : "Use the format 2025-26"} />

        <Button title="Save and continue" onPress={() => void save()} disabled={!canSave} loading={saving} />
      </Card>
    </Screen>
  );
}

const useStyles = makeStyles((colors) => ({
  flex: { flex: 1 },
  row: { flexDirection: "row", gap: spacing.sm },
  gap: { gap: spacing.sm },
  label: { color: colors.ink, fontWeight: "600", fontSize: 14 },
  chosen: { flexDirection: "row", justifyContent: "space-between", alignItems: "center", backgroundColor: colors.brand50, borderRadius: 10, padding: spacing.sm + 4 },
  chosenText: { color: colors.ink, fontWeight: "700", flexShrink: 1 },
  result: { minHeight: 44, justifyContent: "center", borderWidth: 1, borderColor: colors.line, borderRadius: 10, paddingHorizontal: 12, paddingVertical: 8 },
  resultText: { color: colors.ink, fontSize: 15 },
  small: { color: colors.inkMuted, fontSize: 12 },
  addBox: { backgroundColor: colors.canvas, borderRadius: 10, padding: spacing.sm + 4, gap: spacing.sm },
}));
