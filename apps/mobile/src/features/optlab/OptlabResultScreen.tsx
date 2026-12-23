import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useEffect } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { formatWhen, LoadState, SubScreen } from "../academics/shared";
import { deleteExperiment, getExperiment } from "./api";

const f3 = (v: number) => v.toFixed(3);
const BAR = ["#2563eb", "#d97706", "#059669", "#db2777", "#7c3aed", "#0891b2"];

export function OptlabResultScreen({ navigation, route }: NativeStackScreenProps<AppStackParams, "OptlabResult">) {
  const styles = useStyles();
  const { id } = route.params;
  const load = useLoad((s) => getExperiment(id, s), [id]);
  const del = useSubmit();
  const e = load.data;
  const active = e?.status === "queued" || e?.status === "running";
  useEffect(() => {
    if (!active) return;
    const t = setInterval(load.reload, 2000);
    return () => clearInterval(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active]);

  const r = e?.report;
  const lows = r?.results.map((x) => x.objective.ci_low) ?? [];
  const highs = r?.results.map((x) => x.objective.ci_high) ?? [];
  const lo = lows.length ? Math.min(...lows) : 0;
  const hi = highs.length ? Math.max(...highs) : 1;
  const span = hi - lo || 1;
  const pos = (v: number) => `${Math.max(0, Math.min(100, ((v - lo) / span) * 90 + 5))}%` as `${number}%`;

  return (
    <SubScreen title={e ? e.name || `${e.config.workload} workload` : "Experiment"} subtitle="Generated study weeks, our own objective." onBack={navigation.goBack}>
      <LoadState loading={load.loading && !e} error={load.error} onRetry={load.reload}>
        {e && (
          <>
            <Card>
              <Text accessibilityLiveRegion="polite" style={styles.body}>
                Status: <Text style={styles.strong}>{e.status}</Text>
                {active ? " (refreshes by itself)" : ""} · started {formatWhen(e.created_at)}
              </Text>
              {e.error && <ErrorBanner message={e.error} />}
              <Button
                title={active ? "Cancel and delete" : "Delete"}
                variant="secondary"
                loading={del.pending}
                onPress={() => void del.run(() => deleteExperiment(id), navigation.goBack)}
              />
              {del.banner && <ErrorBanner message={del.banner} />}
            </Card>

            {r && e.meta && (
              <>
                <Card>
                  <Text accessibilityRole="header" style={styles.title}>Results</Text>
                  <Text style={styles.body}>
                    Highest mean objective: <Text style={styles.strong}>{e.meta.best_algorithm}</Text> ({f3(e.meta.best_mean_objective)}).{" "}
                    {r.results.every((x) => x.feasible_percent === 100) ? "Every schedule passed the independent constraint validator." : "Some schedules failed the validator; see Feasible %."}
                  </Text>
                  {r.results.map((x, i) => (
                    <View key={x.algorithm} style={styles.row} accessible accessibilityLabel={`${x.algorithm}: mean objective ${f3(x.objective.mean)}, 95% interval ${f3(x.objective.ci_low)} to ${f3(x.objective.ci_high)}, feasible ${x.feasible_percent} percent`}>
                      <Text style={styles.strong}>{x.algorithm}</Text>
                      <View style={styles.track}>
                        <View style={[styles.whisker, { left: pos(x.objective.ci_low), width: `${Math.max(1, parseFloat(pos(x.objective.ci_high)) - parseFloat(pos(x.objective.ci_low)))}%` }]} />
                        <View style={[styles.dot, { left: pos(x.objective.mean), backgroundColor: BAR[i % BAR.length] ?? "#2563eb" }]} />
                      </View>
                      <Text style={styles.muted}>
                        {f3(x.objective.mean)} ({f3(x.objective.ci_low)} to {f3(x.objective.ci_high)}) · coverage {f3(x.coverage.mean)} · deadline {f3(x.deadline.mean)} · unscheduled {f3(x.unscheduled_tasks.mean)} · feasible {x.feasible_percent}% · {x.runtime_ms.mean.toFixed(1)} ms
                      </Text>
                    </View>
                  ))}
                  <Text style={styles.muted}>Dots are means; the bar is the 95% interval over runs. The scale does not start at zero ({f3(lo)} to {f3(hi)}), so compare positions.</Text>
                </Card>

                <Card>
                  <Text accessibilityRole="header" style={styles.title}>Convergence</Text>
                  <Text style={styles.muted}>Mean best objective found so far, at shares of the evaluation budget (higher is better).</Text>
                  {r.results.filter((x) => x.convergence.length > 0).map((x) => {
                    const n = x.convergence.length;
                    const at = [0.25, 0.5, 0.75, 1].map((p) => `${Math.round(p * 100)}% ${f3(x.convergence[Math.max(0, Math.round(p * n) - 1)] ?? 0)}`);
                    return <Text key={x.algorithm} style={styles.body}><Text style={styles.strong}>{x.algorithm}</Text>: {at.join(" · ")}</Text>;
                  })}
                  {r.results.every((x) => x.convergence.length === 0) && <Text style={styles.muted}>No search algorithm was run.</Text>}
                </Card>

                <Card>
                  <Text accessibilityRole="header" style={styles.title}>Paired comparisons</Text>
                  <Text style={styles.muted}>First minus second, paired by instance. If the interval contains 0, the data do not separate them.</Text>
                  {r.paired_vs_baselines.map((p) => (
                    <Text key={`${p.algorithm}-${p.baseline}`} style={styles.body}>
                      {p.algorithm} vs {p.baseline}: {f3(p.objective_difference.mean)} ({f3(p.objective_difference.ci_low)} to {f3(p.objective_difference.ci_high)}) · better {p.wins}, worse {p.losses}, equal {p.ties}
                    </Text>
                  ))}
                </Card>

                <Card>
                  <Text accessibilityRole="header" style={styles.title}>Reproducibility</Text>
                  <Text style={styles.body}>Engine {e.meta.engine_version} · {e.meta.go_version} · {(e.meta.duration_ms / 1000).toFixed(1)} s</Text>
                  <Text style={styles.body}>Configuration hash:</Text>
                  <Text selectable style={styles.mono}>{e.meta.config_hash}</Text>
                  <Text style={styles.body}>{e.meta.instance_seeds}</Text>
                  <Text style={styles.body}>{e.meta.run_seed_rule}</Text>
                  <Text style={styles.body}>
                    Weights: {Object.entries(e.meta.objective_weights).map(([k, w]) => `${k} ${w}`).join(" · ")}
                  </Text>
                  {e.meta.notes.map((n) => <Text key={n} style={styles.muted}>{n}</Text>)}
                  <Text style={styles.muted}>Exporting results (JSON and CSV) is available on the web app.</Text>
                </Card>
              </>
            )}
          </>
        )}
      </LoadState>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 17 },
  body: { color: colors.ink, fontSize: 14, lineHeight: 20 },
  strong: { color: colors.ink, fontWeight: "700" },
  muted: { color: colors.inkMuted, fontSize: 13, lineHeight: 18 },
  mono: { color: colors.ink, fontFamily: "monospace", fontSize: 11 },
  row: { gap: 4, paddingVertical: spacing.xs },
  track: { height: 16, backgroundColor: colors.soft, borderRadius: 8, position: "relative" },
  whisker: { position: "absolute", top: 7, height: 2, backgroundColor: colors.ink },
  dot: { position: "absolute", top: 2, width: 12, height: 12, borderRadius: 6, marginLeft: -6 },
}));
