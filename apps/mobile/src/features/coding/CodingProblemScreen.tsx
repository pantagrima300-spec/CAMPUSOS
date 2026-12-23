import { CODE_LANGUAGES, LANGUAGE_LABELS, STARTERS, runInputSchema, submitInputSchema, validate, type CodeLanguage, type Submission } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useEffect, useState } from "react";
import { Text } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { LoadState, SubScreen } from "../academics/shared";
import { getProblem, getStatus, getSubmission, run, submit } from "./api";
import { ResultView } from "./ResultView";

const POLL_MS = 1000;

export function CodingProblemScreen({ navigation, route }: NativeStackScreenProps<AppStackParams, "CodingProblem">) {
  const styles = useStyles();
  const { id } = route.params;
  const problem = useLoad((s) => getProblem(id, s), [id]);
  const status = useLoad(getStatus);
  const [language, setLanguage] = useState<CodeLanguage>("python");
  const [sources, setSources] = useState<Partial<Record<CodeLanguage, string>>>({});
  const [stdin, setStdin] = useState("");
  const [sub, setSub] = useState<Submission | null>(null);
  const [lost, setLost] = useState(false);
  const start = useSubmit();

  const source = sources[language] ?? STARTERS[language];
  const enabled = status.data?.enabled ?? false;
  const inFlight = sub !== null && sub.status !== "done";

  // Poll until the worker has finished the submission.
  useEffect(() => {
    if (!sub || sub.status === "done") return;
    const ctl = new AbortController();
    const timer = setTimeout(() => {
      getSubmission(sub.id, ctl.signal).then(setSub, () => { if (!ctl.signal.aborted) setLost(true); });
    }, POLL_MS);
    return () => {
      ctl.abort();
      clearTimeout(timer);
    };
  }, [sub]);

  const go = async (kind: "run" | "submit") => {
    start.setBanner(null);
    setLost(false);
    const r = kind === "run" ? validate(runInputSchema, { language, source, stdin }) : validate(submitInputSchema, { language, source });
    if (!r.data) return start.setBanner(Object.values(r.errors ?? {})[0] ?? "Check your code.");
    const body = r.data;
    await start.run(async () => setSub(kind === "run" ? await run(body as Parameters<typeof run>[0]) : await submit(id, body)));
  };

  const p = problem.data;
  return (
    <SubScreen title={p?.title ?? "Problem"} onBack={navigation.goBack}>
      <LoadState loading={problem.loading && !p} error={problem.error} onRetry={problem.reload}>
        {p && (
          <>
            <Card>
              <Text style={styles.body}>{p.statement}</Text>
              <Text style={styles.muted}>{p.time_limit_ms} ms · {p.memory_mb} MB · {p.tests.length} tests</Text>
              {p.tests.map((t) => (
                <Text key={t.id} style={styles.mono} selectable>Test {t.position}: {t.input === "" ? "(no input)" : t.input} → {t.expected_output}</Text>
              ))}
            </Card>
            <OptionList label="Language" options={CODE_LANGUAGES.map((l) => ({ id: l, name: LANGUAGE_LABELS[l] }))} value={language} onChange={(l) => l && setLanguage(l as CodeLanguage)} emptyText="" />
            <TextField label="Code" value={source} onChangeText={(t) => setSources((s) => ({ ...s, [language]: t }))} multiline autoCapitalize="none" autoCorrect={false} spellCheck={false} hint="Read standard input, print to standard output. Up to 16 KB." />
            <TextField label="Custom input for a trial run" value={stdin} onChangeText={setStdin} multiline autoCapitalize="none" autoCorrect={false} />
            {start.banner && <ErrorBanner message={start.banner} />}
            {!enabled && status.data && <Text style={styles.warn}>Running code is unavailable right now.</Text>}
            <Button title="Run with my input" variant="secondary" onPress={() => void go("run")} disabled={!enabled || start.pending || inFlight} />
            <Button title="Submit against all tests" onPress={() => void go("submit")} disabled={!enabled || start.pending || inFlight} loading={start.pending} />
            {lost && <ErrorBanner message="We lost contact while waiting for the result. Open Past submissions to see it." />}
            {sub && <ResultView s={sub} />}
          </>
        )}
      </LoadState>
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  body: { color: colors.ink, fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13 },
  mono: { color: colors.ink, fontFamily: "monospace", fontSize: 12 },
  warn: { color: colors.warn, fontWeight: "600" },
}));
