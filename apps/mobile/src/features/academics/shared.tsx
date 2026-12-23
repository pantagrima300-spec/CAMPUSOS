import type { Subject } from "@campusos/api-contracts";
import type { ReactNode } from "react";
import { Text, View } from "react-native";
import { Card, ErrorBanner, Heading, LinkButton, OptionList, Screen } from "../../components/ui";
import { makeStyles, spacing } from "../../theme";

/** A sub-screen with a back link, heading and the student-entered-data reminder. */
export function SubScreen({ title, subtitle, onBack, children }: { title: string; subtitle?: string; onBack: () => void; children: ReactNode }) {
  return (
    <Screen>
      <LinkButton title="‹ Back" onPress={onBack} />
      <Heading title={title} {...(subtitle ? { subtitle } : {})} />
      {children}
    </Screen>
  );
}

export function LoadState({ loading, error, onRetry, children }: { loading: boolean; error: string | null; onRetry: () => void; children: ReactNode }) {
  const styles = useStyles();
  if (error)
    return (
      <View style={{ gap: spacing.sm }}>
        <ErrorBanner message={error} />
        <LinkButton title="Try again" onPress={onRetry} />
      </View>
    );
  if (loading) return <Text style={styles.muted} accessibilityLiveRegion="polite">Loading…</Text>;
  return <>{children}</>;
}

export function Empty({ children }: { children: ReactNode }) {
  const styles = useStyles();
  return (
    <Card>
      <Text style={styles.muted}>{children}</Text>
    </Card>
  );
}

export function Dot({ colour }: { colour: string }) {
  const styles = useStyles();
  return <View style={[styles.dot, { backgroundColor: colour }]} />;
}

export function SubjectPicker({ subjects, value, onChange, error }: { subjects: Subject[]; value: string; onChange: (id: string) => void; error?: string | undefined }) {
  const styles = useStyles();
  return (
    <View style={{ gap: spacing.xs }}>
      <OptionList label="Subject" options={subjects.map((s) => ({ id: s.id, name: `${s.name} (sem ${s.semester})` }))} value={value} onChange={onChange} emptyText="Add a subject first." />
      {error && <Text style={styles.error}>{error}</Text>}
    </View>
  );
}

export const formatWhen = (iso: string) =>
  new Date(iso).toLocaleString(undefined, { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

const useStyles = makeStyles((colors) => ({
  muted: { color: colors.inkMuted, fontSize: 14, lineHeight: 20 },
  dot: { width: 10, height: 10, borderRadius: 5 },
  error: { color: colors.danger, fontSize: 12, fontWeight: "600" },
}));
