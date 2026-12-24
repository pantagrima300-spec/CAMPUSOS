import { isValidAcademicYear, suggestAcademicYear, type Place, type Taxonomy, type University } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useEffect, useState } from "react";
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

const OTHER = "__other";
const nameOk = (v: string) => v.trim().length >= 2 && v.trim().length <= 120;

export function OnboardingScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Onboarding">) {
  const styles = useStyles();
  const { profile, setProfile } = useProfile();
  const existing = profile?.workspace ?? null;

  const [query, setQuery] = useState("");
  const [debounced, setDebounced] = useState("");
  const [unis, setUnis] = useState<University[] | null>(null);
  const [truncated, setTruncated] = useState(false);
  const [countries, setCountries] = useState<Place[]>([]);
  const [countryFilter, setCountryFilter] = useState("");
  const [country, setCountry] = useState("");
  const [states, setStates] = useState<Place[]>([]);
  const [state, setState] = useState("");
  const [uniId, setUniId] = useState(existing?.university.id ?? "");
  const [uniName, setUniName] = useState(existing?.university.name ?? "");
  const [tax, setTax] = useState<Taxonomy | null>(null);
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
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    const t = setTimeout(() => setDebounced(query.trim()), 250);
    return () => clearTimeout(t);
  }, [query]);

  useEffect(() => {
    if (uniId) return;
    const ctrl = new AbortController();
    api
      .searchUniversities({ q: debounced, country, state }, ctrl.signal)
      .then((r) => {
        setUnis(r.items);
        setTruncated(r.truncated);
      })
      .catch((e: unknown) => !ctrl.signal.aborted && setBanner(messageOf(e, "Could not load universities.")));
    return () => ctrl.abort();
  }, [debounced, uniId, country, state]);

  useEffect(() => {
    api.listCountries().then(setCountries).catch(() => undefined);
  }, []);
  useEffect(() => {
    setStates([]);
    if (country) api.listStates(country).then(setStates).catch(() => undefined);
  }, [country]);

  useEffect(() => {
    api.getTaxonomy().then(setTax).catch(() => undefined); // the lists are a convenience; "Other" still works without them
  }, []);

  const known = (n: string) => !!tax?.levels.some((l) => l.programmes.some((p) => p.name === n));
  const degreeIsOther = degree === OTHER || (!!degree && !!tax && !known(degree));
  const degreeName = degree === OTHER ? degreeOther.trim() : degree;
  const group = tax?.levels.flatMap((l) => l.programmes).find((p) => p.name === degreeName)?.group ?? "";
  const branchList = (group && tax?.groups[group]) || [];
  const branchIsOther = branch === OTHER || (!!branch && !branchList.includes(branch));
  const branchName = branch === OTHER ? branchOther.trim() : branch;
  const programmeOptions = [...(tax?.levels.find((l) => l.key === level)?.programmes.map((p) => ({ id: p.name, name: p.name })) ?? []), { id: OTHER, name: "Other (type your own)" }];
  const branchOptions = [...branchList.map((b) => ({ id: b, name: b })), { id: OTHER, name: "Other (type your own)" }];

  const semesterNum = Number(semester);
  const semOk = Number.isInteger(semesterNum) && semesterNum >= 1 && semesterNum <= 24;
  const yearOk = isValidAcademicYear(year);
  const otherOk = (degree !== OTHER || nameOk(degreeOther)) && (branch !== OTHER || nameOk(branchOther));
  const canSave = !!uniId && semOk && yearOk && otherOk;

  function chooseUniversity(id: string, name: string) {
    setUniId(id);
    setUniName(name);
    setBanner(null);
  }

  async function save() {
    setBanner(null);
    setSaving(true);
    try {
      let department_id: string | null = null;
      let programme_id: string | null = null;
      if (degreeName || branchName) {
        const dept = await api.createDepartment(uniId, branchName || "General");
        department_id = dept.id;
        if (degreeName) programme_id = (await api.createProgramme(dept.id, degreeName)).id;
      }
      const p = await api.saveWorkspace({ university_id: uniId, department_id, programme_id, semester: semesterNum, academic_year: year });
      setProfile(p); // first-time setup: navigator swaps to the dashboard automatically
      if (navigation.canGoBack()) navigation.goBack(); // editing from the dashboard
    } catch (e) {
      setBanner(messageOf(e, "Could not save. Please try again."));
      setSaving(false);
    }
  }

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
            {!country ? (
              <>
                <TextField label="Country (type to filter)" value={countryFilter} onChangeText={setCountryFilter} autoCorrect={false} />
                {countryFilter.trim().length >= 1 &&
                  countries
                    .filter((c) => c.name.toLowerCase().includes(countryFilter.trim().toLowerCase()))
                    .slice(0, 6)
                    .map((c) => (
                      <Pressable key={c.name} accessibilityRole="button" accessibilityLabel={`Country ${c.name}`} onPress={() => { setCountry(c.name); setState(""); }} style={styles.result}>
                        <Text style={styles.resultText}>{c.name} ({c.count})</Text>
                      </Pressable>
                    ))}
              </>
            ) : (
              <>
                <View style={styles.chosen}>
                  <Text style={styles.chosenText}>{country}</Text>
                  <LinkButton title="Change country" onPress={() => { setCountry(""); setState(""); setCountryFilter(""); }} />
                </View>
                {states.length > 0 && (
                  <OptionList label="State / region" options={states.map((st) => ({ id: st.name, name: `${st.name} (${st.count})` }))} value={state} onChange={setState} emptyText="" />
                )}
              </>
            )}
            <TextField label={country ? "Filter by name" : "Search for your university"} value={query} onChangeText={setQuery} placeholder="e.g. Graphic Era" autoCorrect={false} />
            {unis?.map((u) => (
              <Pressable key={u.id} accessibilityRole="button" onPress={() => chooseUniversity(u.id, u.name)} style={styles.result}>
                <Text style={styles.resultText}>{u.name}</Text>
                {!!u.state && !state && <Text style={styles.small}>{u.state}</Text>}
                {!!state && !u.state && <Text style={styles.small}>state not recorded</Text>}
                {u.source === "student" && <Text style={styles.small}>added by a student</Text>}
              </Pressable>
            ))}
            {unis?.length === 0 && <Text style={styles.small}>No match yet.</Text>}
            {truncated && <Text style={styles.small}>Showing the first 300. Type part of the name to narrow the list.</Text>}
            <Text style={styles.label}>My university is not in this list</Text>
            <Text style={styles.small}>Private and deemed universities included. Just type its full name and save it; no search needed.</Text>
            <TextField label="Your university's name" value={customName} onChangeText={setCustomName} placeholder="e.g. Graphic Era Deemed to be University" autoCorrect={false} />
            <TextField label="State (optional)" value={customState} onChangeText={setCustomState} placeholder={state || "e.g. Uttarakhand"} autoCorrect={false} />
            <Button
              variant="secondary"
              title="Save my university"
              disabled={customName.trim().length < 2 || addingUni}
              onPress={() => {
                setAddingUni(true);
                setBanner(null);
                api
                  .createUniversity(customName.trim(), country || undefined, customState.trim() || state || undefined)
                  .then((u) => chooseUniversity(u.id, u.name))
                  .catch((e: unknown) => setBanner(messageOf(e, "Could not save your university.")))
                  .finally(() => setAddingUni(false));
              }}
            />
          </View>
        )}

        <Text style={styles.label}>Your course</Text>
        <OptionList
          label="Level"
          options={(tax?.levels ?? []).map((l) => ({ id: l.key, name: l.label }))}
          value={level}
          onChange={(id) => { setLevel(id); setDegree(""); setBranch(""); }}
          emptyText="Loading…"
        />
        {!!level && <OptionList label="Programme" options={programmeOptions} value={degreeIsOther ? OTHER : degree} onChange={(id) => { setDegree(id); setBranch(""); }} emptyText="" />}
        {degreeIsOther && <TextField label="Your programme" value={degree === OTHER ? degreeOther : degree} onChangeText={(v) => { setDegree(OTHER); setDegreeOther(v); }} placeholder="e.g. B.Sc Aviation" />}
        {(!!degreeName || degreeIsOther) && <OptionList label="Branch / field of study" options={branchOptions} value={branchIsOther ? OTHER : branch} onChange={setBranch} emptyText="" />}
        {branchIsOther && <TextField label="Your branch" value={branch === OTHER ? branchOther : branch} onChangeText={(v) => { setBranch(OTHER); setBranchOther(v); }} placeholder="e.g. Quantum Computing" />}
        {tax && <Text style={styles.small}>{tax.statement}</Text>}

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
