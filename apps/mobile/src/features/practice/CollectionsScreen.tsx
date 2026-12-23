import { collectionInputSchema, validate } from "@campusos/api-contracts";
import type { NativeStackScreenProps } from "@react-navigation/native-stack";
import { useState } from "react";
import { Alert, Text } from "react-native";
import { Button, Card, ErrorBanner, LinkButton, TextField } from "../../components/ui";
import type { AppStackParams } from "../../navigation/types";
import { makeStyles } from "../../theme";
import { useLoad, useSubmit } from "../academics/hooks";
import { Empty, LoadState, SubScreen } from "../academics/shared";
import { createCollection, deleteCollection, listCollections, updateCollection } from "./api";

export function CollectionsScreen({ navigation }: NativeStackScreenProps<AppStackParams, "PracticeCollections">) {
  const styles = useStyles();
  const list = useLoad(listCollections);
  const add = useSubmit();
  const act = useSubmit();
  const [name, setName] = useState("");
  const [renaming, setRenaming] = useState<{ id: string; name: string } | null>(null);

  const create = async () => {
    const r = validate(collectionInputSchema, { name, description: "" });
    add.setErrors(r.errors ?? {});
    add.setBanner(null);
    if (!r.data) return;
    const input = r.data;
    await add.run(() => createCollection(input), () => {
      setName("");
      list.reload();
    });
  };
  const confirmDelete = (id: string, n: string) =>
    Alert.alert(`Delete "${n}"?`, "Its questions stay in your bank.", [
      { text: "Cancel", style: "cancel" },
      { text: "Delete", style: "destructive", onPress: () => void act.run(() => deleteCollection(id), list.reload) },
    ]);

  return (
    <SubScreen title="Collections" subtitle="Group questions your own way, then practise from one. Add questions to a collection from the Question bank." onBack={navigation.goBack}>
      <Card>
        <Text style={styles.title}>New collection</Text>
        {add.banner && <ErrorBanner message={add.banner} />}
        <TextField label="Name" value={name} onChangeText={setName} error={add.errors.name} maxLength={80} />
        <Button title="Create collection" onPress={() => void create()} loading={add.pending} />
      </Card>
      {act.banner && <ErrorBanner message={act.banner} />}
      <LoadState loading={list.loading && !list.data} error={list.error} onRetry={list.reload}>
        {list.data?.items.length === 0 && <Empty>No collections yet.</Empty>}
        {list.data?.items.map((c) => (
          <Card key={c.id}>
            {renaming?.id === c.id ? (
              <>
                <TextField label={`Rename ${c.name}`} value={renaming.name} onChangeText={(t) => setRenaming({ id: c.id, name: t })} maxLength={80} error={act.errors.name} />
                <Button title="Save name" onPress={() => void act.run(() => updateCollection(c.id, { name: renaming.name, description: "" }), () => { setRenaming(null); list.reload(); })} loading={act.pending} />
                <LinkButton title="Cancel" onPress={() => setRenaming(null)} />
              </>
            ) : (
              <>
                <Text style={styles.body}>{c.name} · {c.questions} question{c.questions === 1 ? "" : "s"}</Text>
                <Button title={`Rename ${c.name}`} variant="secondary" onPress={() => setRenaming({ id: c.id, name: c.name })} />
                <Button title={`Delete ${c.name}`} variant="secondary" onPress={() => confirmDelete(c.id, c.name)} disabled={act.pending} />
              </>
            )}
          </Card>
        ))}
      </LoadState>
      <LinkButton title="‹ Back" onPress={navigation.goBack} />
    </SubScreen>
  );
}

const useStyles = makeStyles((colors) => ({
  title: { color: colors.ink, fontWeight: "700", fontSize: 18 },
  body: { color: colors.ink, fontSize: 15 },
}));
