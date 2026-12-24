import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Share, Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useAuth } from "../auth/AuthProvider";
import { useSubmit } from "../academics/hooks";
import { SubScreen } from "../academics/shared";
import { deleteAccount, exportData } from "./api";

export function AccountScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Account">) {
  const styles = useStyles();
  const { signOut } = useAuth();
  const exp = useSubmit();
  const del = useSubmit();
  const [confirming, setConfirming] = useState(false);
  const [password, setPassword] = useState("");
  const [statement, setStatement] = useState<string | null>(null);

  return (
    <SubScreen title="Your data" onBack={() => navigation.goBack()}>
      <Card>
        <Text style={styles.title}>Download my data</Text>
        <Text style={styles.muted}>
          Your own study data as JSON. It leaves out other people's messages and anything the app can recompute, such as search embeddings.
        </Text>
        {exp.banner && <ErrorBanner message={exp.banner} />}
        <Button
          title="Download my data"
          variant="secondary"
          loading={exp.pending}
          onPress={() => void exp.run(async () => { await Share.share({ message: JSON.stringify(await exportData(), null, 2) }); })}
        />
      </Card>

      <Card>
        <Text style={styles.title}>Delete my account</Text>
        {statement ? (
          <View style={{ gap: spacing.sm }}>
            <Text style={styles.body}>{statement}</Text>
            <Button title="Continue" onPress={() => void signOut()} />
          </View>
        ) : (
          <>
            <Text style={styles.muted}>
              This permanently deletes your account and study data. Study rooms you own pass to the longest-standing member, or are deleted if nobody else is in them. Messages you wrote stay in rooms, without your name. Backups are not erased immediately.
            </Text>
            {del.banner && <ErrorBanner message={del.banner} />}
            {!confirming ? (
              <Button title="I want to delete my account" variant="secondary" onPress={() => setConfirming(true)} />
            ) : (
              <View style={{ gap: spacing.sm }}>
                <TextField label="Enter your password to confirm" secureTextEntry value={password} onChangeText={setPassword} error={del.errors.password} />
                <Button
                  title="Permanently delete my account"
                  loading={del.pending}
                  disabled={password.length === 0}
                  onPress={() => void del.run(async () => { const r = await deleteAccount(password); setStatement(r.statement); })}
                />
                <LinkButton title="Cancel" onPress={() => { setConfirming(false); setPassword(""); }} />
              </View>
            )}
          </>
        )}
      </Card>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 17 },
  body: { color: colors.ink, fontSize: 14, lineHeight: 20 },
  muted: { color: colors.inkMuted, fontSize: 13, lineHeight: 18 },
}));
