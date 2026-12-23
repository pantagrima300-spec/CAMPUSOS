import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { StyleSheet, View } from "react-native";
import { ThemeToggle } from "../components/ui";
import { darkPalette, lightPalette, makeStyles, ThemeProvider } from "../theme";

const useStyles = makeStyles((c) => ({ box: { backgroundColor: c.canvas } }));
function Probe() {
  const styles = useStyles();
  return <View testID="box" style={styles.box} />;
}
const bg = () => StyleSheet.flatten(screen.getByTestId("box").props.style).backgroundColor;

describe("theme", () => {
  it("starts light, switches to dark on toggle, restyles screens and remembers the choice", async () => {
    await render(
      <ThemeProvider>
        <ThemeToggle />
        <Probe />
      </ThemeProvider>,
    );
    expect(bg()).toBe(lightPalette.canvas);
    await fireEvent.press(screen.getByLabelText("Switch to dark theme"));
    expect(bg()).toBe(darkPalette.canvas);
    expect(screen.getByLabelText("Switch to light theme")).toBeTruthy();
    expect(SecureStore.setItemAsync).toHaveBeenCalledWith("campusos.theme", "dark");
  });

  it("restores a saved choice", async () => {
    await SecureStore.setItemAsync("campusos.theme", "dark");
    await render(
      <ThemeProvider>
        <Probe />
      </ThemeProvider>,
    );
    await waitFor(() => expect(bg()).toBe(darkPalette.canvas));
  });
});
