import { VERDICT_HELP, VERDICT_LABELS, isPass, summariseSubmission, type CodeResult, type Submission } from "@campusos/api-contracts";
import { Text, View } from "react-native";
import { Card } from "../../components/ui";
import { makeStyles, useTheme } from "../../theme";

function Block({ title, text }: { title: string; text: string }) {
  const styles = useStyles();
  return (
    <View>
      <Text style={styles.muted}>{title}</Text>
      <Text style={styles.mono} selectable>{text === "" ? " " : text}</Text>
    </View>
  );
}

function Row({ r, kind }: { r: CodeResult; kind: Submission["kind"] }) {
  const styles = useStyles();
  if (kind === "run") {
    return (
      <View style={styles.gap}>
        {r.stdout !== "" && <Block title="Output" text={r.stdout} />}
        {r.stderr !== "" && <Block title="Error output" text={r.stderr} />}
        {r.stdout === "" && r.stderr === "" && <Text style={styles.muted}>The program printed nothing.</Text>}
      </View>
    );
  }
  return (
    <View style={styles.test}>
      <Text style={styles.bold}>Test {r.position}: {VERDICT_LABELS[r.verdict]}{r.verdict === "skipped" ? "" : ` · ${r.time_ms} ms`}</Text>
      {r.verdict === "skipped" && <Text style={styles.muted}>Not run: judging stops at the first failing test.</Text>}
      {r.verdict !== "skipped" && r.verdict !== "accepted" && (
        <>
          <Block title="Input" text={r.input} />
          <Block title="Expected" text={r.expected} />
          <Block title="Your output" text={r.stdout} />
          {r.stderr !== "" && <Block title="Error output" text={r.stderr} />}
        </>
      )}
    </View>
  );
}

/** Headline, hint, then per-test detail for a submission (finished or in flight). */
export function ResultView({ s }: { s: Submission }) {
  const styles = useStyles();
  const { colors } = useTheme();
  const help = s.verdict ? VERDICT_HELP[s.verdict] : undefined;
  const colour = s.verdict === null ? colors.inkMuted : isPass(s.verdict) ? colors.ok : colors.danger;
  return (
    <Card>
      <Text accessibilityLiveRegion="polite" style={[styles.headline, { color: colour }]}>
        {s.verdict ? VERDICT_LABELS[s.verdict] : "Pending"}: {summariseSubmission(s)}
      </Text>
      {help && <Text style={styles.muted}>{help}</Text>}
      {s.error && <Text style={styles.err}>{s.error}</Text>}
      {s.status === "done" && s.results.map((r) => <Row key={r.position} r={r} kind={s.kind} />)}
    </Card>
  );
}

const useStyles = makeStyles((colors) => ({
  headline: { fontSize: 15, fontWeight: "700" },
  muted: { color: colors.inkMuted, fontSize: 13 },
  bold: { color: colors.ink, fontWeight: "700", fontSize: 14 },
  err: { color: colors.danger, fontSize: 13 },
  mono: { color: colors.ink, fontFamily: "monospace", fontSize: 12, backgroundColor: colors.soft, padding: 6, borderRadius: 6 },
  gap: { gap: 6 },
  test: { gap: 4, borderTopWidth: 1, borderTopColor: colors.line, paddingTop: 8 },
}));
