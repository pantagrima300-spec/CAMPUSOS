import type { ReactNode } from "react";
import { ActivityIndicator, KeyboardAvoidingView, Platform, Pressable, ScrollView, Text, TextInput, View, type TextInputProps } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { makeStyles, radius, spacing, useTheme } from "../theme";

/** Scrollable, keyboard-aware screen container with safe-area padding. */
export function Screen({ children }: { children: ReactNode }) {
  const styles = useStyles();
  return (
    <SafeAreaView style={styles.safe} edges={["top", "bottom"]}>
      <KeyboardAvoidingView style={styles.flex} behavior={Platform.OS === "ios" ? "padding" : undefined}>
        <ScrollView contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
          {children}
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

export function Heading({ eyebrow, title, subtitle }: { eyebrow?: string; title: string; subtitle?: string }) {
  const styles = useStyles();
  return (
    <View style={styles.gap}>
      {eyebrow && <Text style={styles.eyebrow}>{eyebrow}</Text>}
      <Text accessibilityRole="header" style={styles.title}>
        {title}
      </Text>
      {subtitle && <Text style={styles.muted}>{subtitle}</Text>}
    </View>
  );
}

export function Card({ children }: { children: ReactNode }) {
  const styles = useStyles();
  return <View style={styles.card}>{children}</View>;
}

export function Button({
  title,
  onPress,
  disabled,
  loading,
  variant = "primary",
}: {
  title: string;
  onPress: () => void;
  disabled?: boolean;
  loading?: boolean;
  variant?: "primary" | "secondary";
}) {
  const styles = useStyles();
  const { colors } = useTheme();
  const off = disabled || loading;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: !!off, busy: !!loading }}
      disabled={off}
      onPress={onPress}
      style={[styles.button, variant === "primary" ? styles.primary : styles.secondary, off && styles.disabled]}
    >
      {loading ? (
        <ActivityIndicator color={variant === "primary" ? colors.onBrand : colors.ink} />
      ) : (
        <Text style={[styles.buttonText, variant === "primary" ? styles.onPrimary : styles.onSecondary]}>{title}</Text>
      )}
    </Pressable>
  );
}

export function LinkButton({ title, onPress }: { title: string; onPress: () => void }) {
  const styles = useStyles();
  return (
    <Pressable accessibilityRole="link" onPress={onPress} hitSlop={8}>
      <Text style={styles.link}>{title}</Text>
    </Pressable>
  );
}

interface TextFieldProps extends Omit<TextInputProps, "style"> {
  label: string;
  error?: string | undefined;
  hint?: string;
}

export function TextField({ label, error, hint, ...rest }: TextFieldProps) {
  const styles = useStyles();
  const { colors } = useTheme();
  return (
    <View style={styles.field}>
      <Text style={styles.label}>{label}</Text>
      <TextInput
        accessibilityLabel={label}
        placeholderTextColor={colors.inkMuted}
        style={[styles.input, !!error && styles.inputError]}
        {...rest}
      />
      {hint && !error && <Text style={styles.hint}>{hint}</Text>}
      {error && (
        <Text accessibilityLiveRegion="polite" style={styles.error}>
          {error}
        </Text>
      )}
    </View>
  );
}

export function ErrorBanner({ message }: { message: string }) {
  const styles = useStyles();
  return (
    <View accessibilityRole="alert" accessibilityLiveRegion="assertive" style={styles.banner}>
      <Text style={styles.bannerText}>{message}</Text>
    </View>
  );
}

/** A single-choice list (mobile replacement for <select>). */
export function OptionList({
  label,
  options,
  value,
  onChange,
  emptyText,
}: {
  label: string;
  options: { id: string; name: string }[];
  value: string;
  onChange: (id: string) => void;
  emptyText: string;
}) {
  const styles = useStyles();
  return (
    <View style={styles.field} accessibilityRole="radiogroup" accessibilityLabel={label}>
      <Text style={styles.label}>{label}</Text>
      {options.length === 0 && <Text style={styles.hint}>{emptyText}</Text>}
      {options.map((o) => {
        const selected = o.id === value;
        return (
          <Pressable
            key={o.id}
            accessibilityRole="radio"
            accessibilityState={{ selected }}
            onPress={() => onChange(selected ? "" : o.id)}
            style={[styles.option, selected && styles.optionSelected]}
          >
            <Text style={[styles.optionText, selected && styles.optionTextSelected]}>{o.name}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

export function FullScreenSpinner({ label }: { label: string }) {
  const styles = useStyles();
  const { colors } = useTheme();
  return (
    <View style={styles.center} accessibilityLabel={label}>
      <ActivityIndicator size="large" color={colors.brand600} />
      <Text style={styles.muted}>{label}</Text>
    </View>
  );
}

const useStyles = makeStyles((colors) => ({
  flex: { flex: 1 },
  safe: { flex: 1, backgroundColor: colors.canvas },
  content: { padding: spacing.lg, gap: spacing.md, flexGrow: 1 },
  gap: { gap: spacing.xs },
  eyebrow: { color: colors.brand700, fontWeight: "700", fontSize: 12, letterSpacing: 1.2, textTransform: "uppercase" },
  title: { color: colors.ink, fontWeight: "800", fontSize: 28, letterSpacing: -0.6 },
  muted: { color: colors.inkMuted, fontSize: 14, lineHeight: 20 },
  card: { backgroundColor: colors.surface, borderColor: colors.line, borderWidth: 1, borderRadius: radius.card, padding: spacing.md, gap: spacing.md },
  button: { minHeight: 48, borderRadius: 12, alignItems: "center", justifyContent: "center", paddingHorizontal: spacing.md },
  primary: { backgroundColor: colors.brand600 },
  secondary: { backgroundColor: colors.surface, borderColor: colors.line, borderWidth: 1 },
  disabled: { opacity: 0.5 },
  buttonText: { fontWeight: "600", fontSize: 16 },
  onPrimary: { color: colors.onBrand },
  onSecondary: { color: colors.ink },
  link: { color: colors.brand700, fontWeight: "600", fontSize: 14, textDecorationLine: "underline" },
  field: { gap: spacing.xs },
  label: { color: colors.ink, fontWeight: "600", fontSize: 14 },
  input: { minHeight: 48, borderWidth: 1, borderColor: colors.line, borderRadius: 12, paddingHorizontal: 12, color: colors.ink, backgroundColor: colors.soft, fontSize: 16 },
  inputError: { borderColor: colors.danger },
  hint: { color: colors.inkMuted, fontSize: 12 },
  error: { color: colors.danger, fontSize: 12, fontWeight: "600" },
  banner: { backgroundColor: colors.dangerBg, borderRadius: 10, padding: spacing.sm + 4 },
  bannerText: { color: colors.danger, fontWeight: "600", fontSize: 14 },
  option: { minHeight: 44, justifyContent: "center", borderWidth: 1, borderColor: colors.line, borderRadius: 10, paddingHorizontal: 12, backgroundColor: colors.surface },
  optionSelected: { borderColor: colors.brand600, backgroundColor: colors.brand50 },
  optionText: { color: colors.ink, fontSize: 15 },
  optionTextSelected: { color: colors.brand700, fontWeight: "700" },
  toggle: { alignSelf: "flex-start", minHeight: 36, justifyContent: "center", paddingHorizontal: 12, borderRadius: 999, backgroundColor: colors.brand50 },
  center: { flex: 1, alignItems: "center", justifyContent: "center", gap: spacing.sm, backgroundColor: colors.canvas },
}));

/** Light/dark switch. The label says what pressing it does, like the web toggle. */
export function ThemeToggle() {
  const { mode, toggle, colors } = useTheme();
  const styles = useStyles();
  const label = mode === "dark" ? "Switch to light theme" : "Switch to dark theme";
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} onPress={toggle} hitSlop={8} style={styles.toggle}>
      <Text style={{ color: colors.brand700, fontWeight: "700", fontSize: 13 }}>{mode === "dark" ? "Light mode" : "Dark mode"}</Text>
    </Pressable>
  );
}
