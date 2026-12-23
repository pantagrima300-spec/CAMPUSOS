import { joinCodeSchema, roomInputSchema, validate } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles, spacing } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { createRoom, discover, joinByCode, joinOpen, myRooms } from "./api";

export function RoomsScreen({ navigation }: NativeStackScreenProps<AppStackParams, "Rooms">) {
  const styles = useStyles();
  const mine = useLoad(myRooms);
  const [applied, setApplied] = useState("");
  const [q, setQ] = useState("");
  const open = useLoad((signal) => discover(applied, signal), [applied]);
  const create = useSubmit();
  const join = useSubmit();
  const joinOne = useSubmit();
  const [v, setV] = useState({ title: "", goal: "", subject_label: "", visibility: "private" });
  const [code, setCode] = useState("");
  const set = (k: keyof typeof v) => (t: string) => setV((p) => ({ ...p, [k]: t }));
  const go = (id: string) => navigation.navigate("Room", { id });

  const doCreate = async () => {
    const r = validate(roomInputSchema, v);
    create.setErrors(r.errors ?? {});
    create.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    let id = "";
    await create.run(async () => { id = (await createRoom(input)).id; }, () => {
      setV({ title: "", goal: "", subject_label: "", visibility: "private" });
      mine.reload();
      go(id);
    });
  };

  const doJoin = async () => {
    const r = validate(joinCodeSchema, { invite_code: code });
    join.setErrors(r.errors ?? {});
    join.setBanner(null);
    if (!r.data) return;
    const input = r.data.invite_code;
    let id = "";
    const ok = await join.run(async () => { id = (await joinByCode(input)).room.id; }, () => {
      setCode("");
      mine.reload();
      go(id);
    });
    // a wrong code is a 404: say so plainly without revealing whether any room exists
    if (!ok) join.setBanner((b) => (b === "not found" ? "That code did not match an open room. Check it and try again." : b));
  };

  const doJoinOpen = async (id: string) => {
    await joinOne.run(() => joinOpen(id), () => {
      mine.reload();
      go(id);
    });
  };

  return (
    <SubScreen title="Study Rooms" subtitle="A shared study table: a goal, a timer everyone sees, tasks and chat. You can report or block anyone." onBack={navigation.goBack}>
      <LoadState loading={mine.loading && !mine.data} error={mine.error} onRetry={mine.reload}>
        <Text style={styles.section}>Your rooms</Text>
        {mine.data?.items.length === 0 && <Empty>You are not in any rooms yet. Create one, join with a code, or look at the open rooms below.</Empty>}
        {mine.data?.items.map((r) => (
          <Card key={r.id}>
            <Text style={styles.name}>{r.title}</Text>
            <Text style={styles.muted}>
              {r.member_count} member{r.member_count === 1 ? "" : "s"} · {r.visibility === "private" ? "Private" : "Discoverable"} · you are {r.my_role}
              {r.status === "closed" ? " · closed" : ""}
            </Text>
            {!!r.goal && <Text style={styles.muted}>{r.goal}</Text>}
            <Button title={`Open ${r.title}`} variant="secondary" onPress={() => go(r.id)} />
          </Card>
        ))}
      </LoadState>

      <Card>
        <Text style={styles.name}>Create a room</Text>
        {create.banner && <ErrorBanner message={create.banner} />}
        <TextField label="Title" value={v.title} onChangeText={set("title")} error={create.errors.title} maxLength={100} />
        <TextField label="Study goal" value={v.goal} onChangeText={set("goal")} error={create.errors.goal} maxLength={500} />
        <TextField label="Subject or topic (optional)" value={v.subject_label} onChangeText={set("subject_label")} error={create.errors.subject_label} maxLength={100} />
        <OptionList label="Who can find it" options={[{ id: "private", name: "Private: invite code only" }, { id: "discoverable", name: "Discoverable: students at my university" }]} value={v.visibility} onChange={(id) => id && set("visibility")(id)} emptyText="" />
        <Button title="Create room" onPress={() => void doCreate()} loading={create.pending} />
      </Card>

      <Card>
        <Text style={styles.name}>Join with an invite code</Text>
        {join.banner && <ErrorBanner message={join.banner} />}
        <TextField label="Invite code" value={code} onChangeText={setCode} error={join.errors.invite_code} autoCapitalize="characters" autoCorrect={false} maxLength={20} />
        <Button title="Join room" onPress={() => void doJoin()} loading={join.pending} />
      </Card>

      <Text style={styles.section}>Open rooms at your university</Text>
      <TextField label="Search rooms" value={q} onChangeText={setQ} maxLength={100} returnKeyType="search" onSubmitEditing={() => setApplied(q.trim())} />
      <Button title="Search" variant="secondary" onPress={() => setApplied(q.trim())} />
      {joinOne.banner && <ErrorBanner message={joinOne.banner} />}
      <LoadState loading={open.loading && !open.data} error={open.error} onRetry={open.reload}>
        {open.data?.items.length === 0 && <Empty>No open rooms match. Create one and invite classmates.</Empty>}
        {open.data?.items.map((r) => (
          <Card key={r.id}>
            <Text style={styles.name}>{r.title}</Text>
            <Text style={styles.muted}>
              {r.member_count} member{r.member_count === 1 ? "" : "s"} · started by {r.owner.display_name}
              {r.subject_label ? ` · ${r.subject_label}` : ""}
            </Text>
            {!!r.goal && <Text style={styles.muted}>{r.goal}</Text>}
            <Button title={`Join ${r.title}`} variant="secondary" onPress={() => void doJoinOpen(r.id)} loading={joinOne.pending} />
          </Card>
        ))}
      </LoadState>
      <View />
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  section: { color: colors.ink, fontWeight: "700", fontSize: 18, marginTop: spacing.sm },
  name: { color: colors.ink, fontWeight: "700", fontSize: 16 },
  muted: { color: colors.inkMuted, fontSize: 13 },
}));
