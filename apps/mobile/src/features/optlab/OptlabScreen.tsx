import {
  OPTLAB_ALGORITHMS,
  OPTLAB_LIMITS,
  OPTLAB_PRESETS,
  OPTLAB_WORKLOADS,
  optlabInputSchema,
  optlabTotalEvaluations,
  validate,
  type FieldErrors,
  type OptlabWeights,
} from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Pressable, Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, formatWhen, LoadState, SubScreen } from "../academics/shared";
import { createExperiment, getMeta, listExperiments } from "./api";

const WEIGHT_KEYS: (keyof OptlabWeights)[] = ["coverage", "deadline", "balance", "switching", "preference", "revision"];

export function OptlabScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Optlab">) {
  const styles = useStyles();
  const meta = useLoad(getMeta);
  const history = useLoad(listExperiments);
  const submit = useSubmit();
  const [v, setV] = useState({ name: "", workload: "medium", instances: "10", repeats: "2", evaluations: "1000", preset: "default" });
  const [algos, setAlgos] = useState<string[]>(["ga", "gwo"]);
  const [custom, setCustom] = useState<Record<string, string>>({ coverage: "1", deadline: "1", balance: "0", switching: "0", preference: "0", revision: "0" });
  const [local, setLocal] = useState<FieldErrors>({});
  const errors = { ...submit.errors, ...local };
  const set = (k: keyof typeof v, val: string) => setV((p) => ({ ...p, [k]: val }));
  const isCustom = v.preset === "custom";
  const total = optlabTotalEvaluations({ instances: Number(v.instances) || 0, repeats: Number(v.repeats) || 0, algorithms: algos as never[], evaluations: Number(v.evaluations) || 0 });

  const go = async () => {
    const raw = {
      ...(v.name.trim() ? { name: v.name.trim() } : {}),
      workload: v.workload,
      instances: Number(v.instances),
      repeats: Number(v.repeats),
      evaluations: Number(v.evaluations),
      algorithms: algos,
      ...(isCustom ? { custom_weights: Object.fromEntries(WEIGHT_KEYS.map((k) => [k, Number(custom[k])])) } : { weights_preset: v.preset }),
    };
    const r = validate(optlabInputSchema, raw);
    setLocal(r.errors ?? {});
    if (r.errors) return;
    let id = "";
    const ok = await submit.run(async () => {
      id = (await createExperiment(r.data)).id;
    });
    if (ok) {
      history.reload();
      navigation.navigate("OptlabResult", { id });
    }
  };

  return (
    <SubScreen title="Optimisation Research Lab" subtitle="Compare scheduling algorithms on generated study weeks. An experiment bench, not advice about your own plan." onBack={navigation.goBack}>
      <LoadState loading={meta.loading && !meta.data} error={meta.error} onRetry={meta.reload}>
        {meta.data && (
          <>
            <Card>
              <Text style={styles.body}>{meta.data.statement}</Text>
              <Text style={styles.muted}>Engine version {meta.data.engine_version}. No real student data is used.</Text>
            </Card>
            <Card>
              <Text accessibilityRole="header" style={styles.title}>Configure an experiment</Text>
              {submit.banner && <ErrorBanner message={submit.banner} />}
              <TextField label="Name (optional)" value={v.name} maxLength={80} onChangeText={(t) => set("name", t)} error={errors.name} />
              <OptionList label="Dataset (generated study weeks)" options={OPTLAB_WORKLOADS.map((w) => ({ id: w, name: w }))} value={v.workload} onChange={(id) => id && set("workload", id)} emptyText="" />
              {errors.workload && <Text style={styles.error}>{errors.workload}</Text>}
              <TextField label="Instances" keyboardType="number-pad" value={v.instances} onChangeText={(t) => set("instances", t)} error={errors.instances} hint={`Different generated weeks (${OPTLAB_LIMITS.minInstances}–${OPTLAB_LIMITS.maxInstances})`} />
              <TextField label="Repeats per instance" keyboardType="number-pad" value={v.repeats} onChangeText={(t) => set("repeats", t)} error={errors.repeats} hint={`Different random seeds (1–${OPTLAB_LIMITS.maxRepeats})`} />
              <TextField label="Evaluations per run" keyboardType="number-pad" value={v.evaluations} onChangeText={(t) => set("evaluations", t)} error={errors.evaluations} hint={`Equal budget for every search algorithm (${OPTLAB_LIMITS.minEvaluations}–${OPTLAB_LIMITS.maxEvaluations})`} />

              <View style={{ gap: spacing.xs }}>
                <Text style={styles.label}>Search algorithms</Text>
                {OPTLAB_ALGORITHMS.map((a) => {
                  const on = algos.includes(a);
                  return (
                    <Pressable key={a} accessibilityRole="checkbox" accessibilityLabel={a} accessibilityState={{ checked: on }} onPress={() => setAlgos((p) => (on ? p.filter((x) => x !== a) : [...p, a]))} style={[styles.option, on && styles.optionOn]}>
                      <Text style={styles.body}>{on ? "☑" : "☐"} {a}</Text>
                    </Pressable>
                  );
                })}
                <Text style={styles.muted}>The shipped greedy scheduler and a deadline-aware greedy rule always run as baselines.</Text>
                {errors.algorithms && <Text style={styles.error}>{errors.algorithms}</Text>}
              </View>

              <OptionList label="Objective weights" options={[...OPTLAB_PRESETS, "custom"].map((p) => ({ id: p, name: p.replace("_", " ") }))} value={v.preset} onChange={(id) => id && set("preset", id)} emptyText="" />
              {errors.weights_preset && <Text style={styles.error}>{errors.weights_preset}</Text>}
              {isCustom && (
                <View style={{ gap: spacing.xs }}>
                  <Text style={styles.muted}>Custom weights, 0–10 each (normalised by their sum).</Text>
                  {WEIGHT_KEYS.map((k) => (
                    <TextField key={k} label={`Weight: ${k}`} keyboardType="decimal-pad" value={custom[k] ?? ""} onChangeText={(t) => setCustom((p) => ({ ...p, [k]: t }))} />
                  ))}
                  {errors.custom_weights && <Text style={styles.error}>{errors.custom_weights}</Text>}
                </View>
              )}

              <Text style={styles.muted}>Budget: {total.toLocaleString()} of {OPTLAB_LIMITS.maxTotalEvaluations.toLocaleString()} evaluations</Text>
              <Button title="Run experiment" onPress={() => void go()} loading={submit.pending} />
            </Card>

            <Card>
              <Text accessibilityRole="header" style={styles.title}>Constraints and objectives</Text>
              <Text style={styles.strong}>Hard constraints (re-checked by an independent validator)</Text>
              {meta.data.hard_constraints.map((c) => <Text key={c} style={styles.body}>• {c}</Text>)}
              <Text style={styles.strong}>Objective terms</Text>
              {meta.data.objectives.map((c) => <Text key={c} style={styles.body}>• {c}</Text>)}
              <Text style={styles.muted}>{meta.data.dataset}</Text>
            </Card>
          </>
        )}
      </LoadState>

      <Text accessibilityRole="header" style={styles.title}>Experiment history</Text>
      <LoadState loading={history.loading && !history.data} error={history.error} onRetry={history.reload}>
        {history.data && history.data.items.length === 0 && <Empty>No experiments yet. Configure one above.</Empty>}
        {history.data?.items.map((s) => (
          <Card key={s.id}>
            <Text style={styles.strong}>{s.name || `${s.workload} workload`}</Text>
            <Text style={styles.muted}>
              {s.algorithms.join(", ")} · {s.instances}×{s.repeats} @ {s.evaluations} · {s.status}
              {s.best_algorithm ? ` · best ${s.best_algorithm}` : ""} · {formatWhen(s.created_at)}
            </Text>
            <LinkButton title="Open" onPress={() => navigation.navigate("OptlabResult", { id: s.id })} />
          </Card>
        ))}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 17 },
  body: { color: colors.ink, fontSize: 15 },
  strong: { color: colors.ink, fontWeight: "700", fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  label: { color: colors.ink, fontWeight: "700", fontSize: 14 },
  error: { color: colors.danger, fontSize: 12, fontWeight: "600" },
  option: { borderWidth: 1, borderColor: colors.line, borderRadius: 10, padding: spacing.sm, minHeight: 44, justifyContent: "center" },
  optionOn: { borderColor: colors.brand600, backgroundColor: colors.brand50 },
}));
