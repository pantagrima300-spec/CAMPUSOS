import {
  clock,
  clockOffsetMs,
  mergeMessages,
  messageInputSchema,
  remainingSeconds,
  reportInputSchema,
  resourceInputSchema,
  taskInputSchema,
  timerLabel,
  validate,
  type Timer,
} from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useEffect, useMemo, useState } from "react";
import { Linking, Text, View } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, OptionList, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { useProfile } from "../profile/ProfileProvider";
import { makeStyles, spacing } from "../../theme";
import { useSubmit } from "../academics/hooks";
import { Empty, SubScreen } from "../academics/shared";
import * as api from "./api";
import { useRoom } from "./useRoom";

type Role = "owner" | "moderator" | "member";
const isMod = (r: Role) => r === "owner" || r === "moderator";
const STATUS_TEXT = { connecting: "Connecting…", live: "Live", reconnecting: "Reconnecting…", closed: "Disconnected" } as const;

function TimerCard({ id, timer, role, closed }: { id: string; timer: Timer; role: Role; closed: boolean }) {
  const styles = useStyles();
  const [, setTick] = useState(0); // re-render trigger only: the clock is read fresh below
  const [minutes, setMinutes] = useState("25");
  const act = useSubmit();
  // The offset is taken when this value arrived, so a wrong phone clock cannot skew the countdown.
  const offset = useMemo(() => clockOffsetMs(timer.server_time, Date.now()), [timer.server_time]);
  useEffect(() => {
    if (timer.status !== "running") return;
    const h = setInterval(() => setTick((n) => n + 1), 250);
    return () => clearInterval(h);
  }, [timer.status]);
  const left = remainingSeconds(timer, offset, Date.now());
  const finished = timer.status === "finished" || (timer.status === "running" && left === 0);
  const run = (a: Parameters<typeof api.postTimer>[1]) => void act.run(() => api.postTimer(id, a));
  const custom = Number(minutes);
  return (
    <Card>
      <Text style={styles.name}>Shared timer</Text>
      <Text style={styles.muted}>{finished ? `${timer.phase === "focus" ? "Focus" : "Break"} finished` : timerLabel(timer, left)}</Text>
      <Text accessibilityRole="timer" accessibilityLabel={`${clock(left)} remaining`} style={styles.clock}>{clock(timer.status === "idle" ? 0 : left)}</Text>
      {act.banner && <ErrorBanner message={act.banner} />}
      {isMod(role) && !closed ? (
        <View style={{ gap: spacing.sm }}>
          <Button title="Focus 25" onPress={() => run({ action: "start", phase: "focus", minutes: 25 })} loading={act.pending} />
          <Button title="Break 5" variant="secondary" onPress={() => run({ action: "start", phase: "break", minutes: 5 })} />
          {timer.status === "running" && !finished && <Button title="Pause" variant="secondary" onPress={() => run({ action: "pause" })} />}
          {timer.status === "paused" && <Button title="Resume" variant="secondary" onPress={() => run({ action: "resume" })} />}
          {timer.status !== "idle" && <Button title="Reset" variant="secondary" onPress={() => run({ action: "reset" })} />}
          <TextField label="Custom minutes" value={minutes} onChangeText={setMinutes} keyboardType="number-pad" maxLength={3} />
          <Button title="Start focus" variant="secondary" disabled={!Number.isInteger(custom) || custom < 1 || custom > 180} onPress={() => run({ action: "start", phase: "focus", minutes: custom })} />
        </View>
      ) : (
        <Text style={styles.muted}>Only the owner and moderators control the timer. Everyone sees the same countdown.</Text>
      )}
    </Card>
  );
}

export function RoomScreen({ navigation, route }: NativeStackScreenProps<AppStackParams, "Room">) {
  const styles = useStyles();
  const id = route.params.id;
  const { profile } = useProfile();
  const me = profile?.user.id ?? "";
  const r = useRoom(id, () => navigation.navigate("Rooms"));
  const chat = useSubmit();
  const task = useSubmit();
  const link = useSubmit();
  const manage = useSubmit();
  const reportForm = useSubmit();
  const [text, setText] = useState("");
  const [taskTitle, setTaskTitle] = useState("");
  const [assignee, setAssignee] = useState("");
  const [lv, setLv] = useState({ title: "", url: "" });
  const [reporting, setReporting] = useState<{ type: "message" | "room"; id: string | null; label: string } | null>(null);
  const [reason, setReason] = useState("");
  const [notice, setNotice] = useState<string | null>(null);

  if (!r.detail) {
    return (
      <SubScreen title="Room" onBack={navigation.goBack}>
        {r.error ? <ErrorBanner message={r.error} /> : <Text style={styles.muted} accessibilityLiveRegion="polite">Loading room…</Text>}
      </SubScreen>
    );
  }
  const { room, members, timer } = r.detail;
  const role = room.my_role;
  const closed = room.status === "closed";
  const blockedIds = new Set(r.blocked.map((b) => b.id));
  const known = new Set(members.map((m) => m.user_id));

  const send = async () => {
    const v = validate(messageInputSchema, { content: text });
    chat.setErrors(v.errors ?? {});
    chat.setBanner(null);
    if (!v.data) return;
    const content = v.data.content;
    await chat.run(async () => {
      const m = await api.sendMessage(id, content);
      r.setMessages((cur) => mergeMessages(cur, [m]));
    }, () => setText(""));
  };
  const addTask = async () => {
    const v = validate(taskInputSchema, { title: taskTitle, assigned_to: assignee || null });
    task.setErrors(v.errors ?? {});
    task.setBanner(null);
    if (!v.data) return;
    const input = v.data;
    await task.run(() => api.createTask(id, input), () => { setTaskTitle(""); void r.loadTasks(); });
  };
  const patch = (tid: string, body: Record<string, unknown>) => void task.run(() => api.patchTask(id, tid, body), () => void r.loadTasks());
  const addLink = async () => {
    const v = validate(resourceInputSchema, lv);
    link.setErrors(v.errors ?? {});
    link.setBanner(null);
    if (!v.data) return;
    const input = v.data;
    await link.run(() => api.addResource(id, input), () => { setLv({ title: "", url: "" }); void r.loadResources(); });
  };
  const sendReport = async () => {
    if (!reporting) return;
    const v = validate(reportInputSchema, { target_type: reporting.type, target_id: reporting.id, reason });
    reportForm.setErrors(v.errors ?? {});
    if (!v.data) return;
    const input = v.data;
    await reportForm.run(() => api.report(id, { target_type: input.target_type, target_id: input.target_id, reason: input.reason }), () => {
      setReporting(null);
      setReason("");
      setNotice("Thanks. The room's moderators will see your report.");
    });
  };
  const leave = () => void manage.run(() => api.leaveRoom(id), () => navigation.navigate("Rooms"));

  return (
    <SubScreen title={room.title} subtitle={[room.goal && `Goal: ${room.goal}`, `${room.visibility === "private" ? "Private" : "Discoverable"} · started by ${room.owner.display_name}`].filter(Boolean).join("\n")} onBack={() => navigation.navigate("Rooms")}>
      <View accessibilityLiveRegion="polite"><Text style={[styles.pill, r.status === "live" && !closed ? styles.pillOk : styles.pillWarn]}>{closed ? "Room closed" : STATUS_TEXT[r.status]}</Text></View>
      {r.status === "reconnecting" && <Text style={styles.muted}>Connection lost. Reconnecting; anything you missed will appear automatically.</Text>}
      {r.error && <ErrorBanner message={r.error} />}
      {notice && <Text style={styles.ok} accessibilityLiveRegion="polite">{notice}</Text>}

      <TimerCard id={id} timer={timer} role={role} closed={closed} />

      <Card>
        <Text style={styles.name}>Chat</Text>
        {r.hasMore && <Button title="Load earlier messages" variant="secondary" onPress={() => void r.loadOlder()} />}
        {r.messages.length === 0 && <Text style={styles.muted}>No messages yet. Say hello.</Text>}
        {r.messages.map((m) => (
          <View key={m.id} style={styles.msg}>
            <Text style={styles.item}>{m.sender_name} <Text style={styles.muted}>{new Date(m.created_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}{m.sender_id && !known.has(m.sender_id) ? " · left the room" : ""}</Text></Text>
            <Text style={styles.body}>{m.content}</Text>
            <View style={styles.row}>
              {m.sender_id !== me && <LinkButton title={`Report message from ${m.sender_name}`} onPress={() => setReporting({ type: "message", id: m.id, label: `${m.sender_name}'s message` })} />}
              {(m.sender_id === me || isMod(role)) && !closed && <LinkButton title={`Delete message from ${m.sender_name}`} onPress={() => void manage.run(() => api.deleteMessage(id, m.id), () => r.setMessages((cur) => cur.filter((x) => x.id !== m.id)))} />}
            </View>
          </View>
        ))}
        {chat.banner && <ErrorBanner message={chat.banner} />}
        {closed ? <Text style={styles.muted}>This room is closed. You can read the history but not post.</Text> : (
          <>
            <TextField label="Message" value={text} onChangeText={setText} error={chat.errors.content} maxLength={2000} multiline />
            <Button title="Send" onPress={() => void send()} loading={chat.pending} />
          </>
        )}
      </Card>

      {reporting && (
        <Card>
          <Text style={styles.name}>Report {reporting.label}</Text>
          {reportForm.banner && <ErrorBanner message={reportForm.banner} />}
          <TextField label="What is wrong?" value={reason} onChangeText={setReason} error={reportForm.errors.reason} maxLength={500} />
          <Button title="Send report" onPress={() => void sendReport()} loading={reportForm.pending} />
          <Button title="Cancel" variant="secondary" onPress={() => setReporting(null)} />
        </Card>
      )}

      <Card>
        <Text style={styles.name}>Shared tasks</Text>
        {task.banner && <ErrorBanner message={task.banner} />}
        {r.tasks.length === 0 && <Text style={styles.muted}>No tasks yet.</Text>}
        {r.tasks.map((t) => (
          <View key={t.id} style={styles.msg}>
            <Text style={[styles.item, t.status === "done" && styles.struck]}>{t.title}</Text>
            <Text style={styles.muted}>{t.assignee_name ? `Assigned to ${t.assignee_name}` : "Unassigned"} · {t.status === "done" ? "done" : "to do"}</Text>
            {!closed && (
              <View style={styles.row}>
                <LinkButton title={t.status === "done" ? `Reopen "${t.title}"` : `Mark "${t.title}" done`} onPress={() => patch(t.id, { status: t.status === "done" ? "todo" : "done" })} />
                {!t.assigned_to && <LinkButton title={`Take "${t.title}"`} onPress={() => patch(t.id, { assigned_to: me })} />}
                {t.assigned_to === me && <LinkButton title={`Drop "${t.title}"`} onPress={() => patch(t.id, { assigned_to: null })} />}
                {(t.created_by === me || isMod(role)) && <LinkButton title={`Delete task "${t.title}"`} onPress={() => void task.run(() => api.deleteTask(id, t.id), () => void r.loadTasks())} />}
              </View>
            )}
          </View>
        ))}
        {!closed && (
          <>
            <TextField label="New task" value={taskTitle} onChangeText={setTaskTitle} error={task.errors.title} maxLength={200} />
            <OptionList label="Assign to" options={members.map((m) => ({ id: m.user_id, name: m.display_name }))} value={assignee} onChange={setAssignee} emptyText="" />
            <Button title="Add task" onPress={() => void addTask()} loading={task.pending} />
          </>
        )}
      </Card>

      <Card>
        <Text style={styles.name}>Members ({members.length})</Text>
        {manage.banner && <ErrorBanner message={manage.banner} />}
        {members.map((m) => (
          <View key={m.user_id} style={styles.msg}>
            <Text style={styles.item}>{m.display_name}{m.user_id === me ? " (you)" : ""} <Text style={styles.muted}>{m.role}{m.online ? " · online" : ""}</Text></Text>
            <View style={styles.row}>
              {m.user_id !== me && (blockedIds.has(m.user_id)
                ? <LinkButton title={`Unblock ${m.display_name}`} onPress={() => void manage.run(() => api.unblockUser(m.user_id), () => { void r.loadBlocks(); void r.loadMessages(); })} />
                : <LinkButton title={`Block ${m.display_name}`} onPress={() => void manage.run(() => api.blockUser(m.user_id), () => { setNotice("Blocked. Their messages are now hidden from you."); void r.loadBlocks(); void r.loadMessages(); })} />)}
              {!closed && role === "owner" && m.role !== "owner" && (
                <LinkButton title={`${m.role === "moderator" ? "Demote" : "Make moderator"} ${m.display_name}`} onPress={() => void manage.run(() => api.setRole(id, m.user_id, m.role === "moderator" ? "member" : "moderator"), () => void r.loadDetail())} />
              )}
              {!closed && isMod(role) && m.user_id !== me && m.role !== "owner" && (role === "owner" || m.role === "member") && (
                <LinkButton title={`Remove ${m.display_name}`} onPress={() => void manage.run(() => api.removeMember(id, m.user_id), () => void r.loadDetail())} />
              )}
            </View>
          </View>
        ))}
      </Card>

      <Card>
        <Text style={styles.name}>Shared links</Text>
        {link.banner && <ErrorBanner message={link.banner} />}
        {r.resources.length === 0 && <Text style={styles.muted}>No links yet.</Text>}
        {r.resources.map((x) => (
          <View key={x.id} style={styles.msg}>
            <LinkButton title={x.title} onPress={() => void Linking.openURL(x.url)} />
            <Text style={styles.muted}>{x.url} · added by {x.added_by_name}</Text>
            {!closed && (x.added_by === me || isMod(role)) && <LinkButton title={`Remove link ${x.title}`} onPress={() => void link.run(() => api.deleteResource(id, x.id), () => void r.loadResources())} />}
          </View>
        ))}
        {!closed && (
          <>
            <TextField label="Link title" value={lv.title} onChangeText={(t) => setLv((p) => ({ ...p, title: t }))} error={link.errors.title} maxLength={200} />
            <TextField label="Link (https://…)" value={lv.url} onChangeText={(t) => setLv((p) => ({ ...p, url: t }))} error={link.errors.url} autoCapitalize="none" autoCorrect={false} keyboardType="url" maxLength={2048} />
            <Button title="Add link" onPress={() => void addLink()} loading={link.pending} />
          </>
        )}
      </Card>

      <Card>
        <Text style={styles.name}>Room settings</Text>
        {room.invite_code && (
          <>
            <Text style={styles.body}>Invite code: <Text accessibilityLabel="Invite code" style={styles.code}>{room.invite_code}</Text></Text>
            <Text style={styles.muted}>Anyone with this code can join. Make a new code if it leaks; the old one stops working.</Text>
            {!closed && <Button title="Make a new code" variant="secondary" onPress={() => void manage.run(() => api.newInviteCode(id), () => void r.loadDetail())} />}
          </>
        )}
        {role !== "owner" && <Button title="Leave room" variant="secondary" onPress={leave} />}
        {role === "owner" && !closed && <Button title="Close room" variant="secondary" onPress={() => void manage.run(() => api.closeRoom(id), () => void r.loadDetail())} />}
        <Button title="Report room" variant="secondary" onPress={() => setReporting({ type: "room", id: null, label: "this room" })} />
        {isMod(role) && <Empty>CampusOS has no platform-wide moderators yet: reports go to this room's owner and moderators.</Empty>}
      </Card>
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  name: { color: colors.ink, fontWeight: "700", fontSize: 16 },
  item: { color: colors.ink, fontWeight: "600", fontSize: 14 },
  body: { color: colors.ink, fontSize: 15 },
  muted: { color: colors.inkMuted, fontSize: 13, fontWeight: "400" },
  ok: { color: colors.ok, fontSize: 13, fontWeight: "600" },
  clock: { color: colors.ink, fontSize: 48, fontWeight: "700", fontVariant: ["tabular-nums"] },
  code: { fontFamily: "monospace", fontSize: 18, letterSpacing: 2 },
  msg: { gap: 2, paddingVertical: spacing.xs },
  row: { flexDirection: "row", flexWrap: "wrap", gap: spacing.md },
  struck: { textDecorationLine: "line-through" },
  pill: { alignSelf: "flex-start", borderRadius: 999, paddingHorizontal: 12, paddingVertical: 4, fontSize: 12, fontWeight: "700", overflow: "hidden" },
  pillOk: { backgroundColor: colors.okBg, color: colors.ok },
  pillWarn: { backgroundColor: colors.warnBg, color: colors.warn },
}));
