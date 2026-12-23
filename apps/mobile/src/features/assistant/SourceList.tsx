import { type Source } from "@campusos/api-contracts";
import { Pressable, Text, View } from "react-native";
import { makeStyles, radius, spacing } from "../../theme";

/** Collapsible source excerpts. `open` is controlled so a tapped [n] in an answer can expand its source. */
export function SourceList({ sources, open, onToggle }: { sources: Source[]; open: Record<number, boolean>; onToggle: (ref: number) => void }) {
  const styles = useStyles();
  return (
    <View style={{ gap: spacing.xs }}>
      {sources.map((s) => (
        <View key={`${s.ref}-${s.chunk.id}`} style={styles.box}>
          <Pressable accessibilityRole="button" accessibilityState={{ expanded: !!open[s.ref] }} onPress={() => onToggle(s.ref)}>
            <Text style={styles.head}>
              [{s.ref}] {s.chunk.document_title}
              {s.chunk.page > 0 ? `, page ${s.chunk.page}` : ""}
            </Text>
          </Pressable>
          {open[s.ref] && <Text style={styles.body}>{s.chunk.content}</Text>}
        </View>
      ))}
    </View>
  );
}

const useStyles = makeStyles((colors) => ({
  box: { borderWidth: 1, borderColor: colors.line, borderRadius: radius.card, padding: spacing.sm, gap: spacing.xs },
  head: { fontSize: 12, fontWeight: "600", color: colors.ink },
  body: { fontSize: 12, color: colors.inkMuted, lineHeight: 18 },
}));
