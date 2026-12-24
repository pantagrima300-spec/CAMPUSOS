import { DarkTheme, DefaultTheme, NavigationContainer } from "@react-navigation/native";
import { createNativeStackNavigator } from "@react-navigation/native-stack";
import { Text, View } from "react-native";
import { Button, FullScreenSpinner } from "../components/ui";
import { AcademicsHomeScreen } from "../features/academics/AcademicsHomeScreen";
import { AssignmentsScreen } from "../features/academics/AssignmentsScreen";
import { AttendanceScreen } from "../features/academics/AttendanceScreen";
import { ExamsScreen } from "../features/academics/ExamsScreen";
import { SubjectsScreen } from "../features/academics/SubjectsScreen";
import { TimetableScreen } from "../features/academics/TimetableScreen";
import { LoginScreen, RegisterScreen } from "../features/auth/AuthScreens";
import { useAuth } from "../features/auth/AuthProvider";
import { PlannerAvailabilityScreen, PlannerScreen, PlannerTopicsScreen } from "../features/planner/screens";
import { RoomScreen } from "../features/rooms/RoomScreen";
import { AssistantChatScreen } from "../features/assistant/AssistantChatScreen";
import { AssistantScreen } from "../features/assistant/AssistantScreen";
import { CodingHistoryScreen } from "../features/coding/CodingHistoryScreen";
import { CodingProblemScreen } from "../features/coding/CodingProblemScreen";
import { CodingScreen } from "../features/coding/CodingScreen";
import { CareerDsaScreen } from "../features/career/CareerDsaScreen";
import { CareerOpportunitiesScreen } from "../features/career/CareerOpportunitiesScreen";
import { CareerProjectsScreen } from "../features/career/CareerProjectsScreen";
import { CareerScreen } from "../features/career/CareerScreen";
import { InsightsScreen } from "../features/insights/InsightsScreen";
import { CollectionsScreen } from "../features/practice/CollectionsScreen";
import { PapersScreen, PaperScreen } from "../features/practice/PapersScreen";
import { EvaluationScreen } from "../features/practice/EvaluationScreen";
import { ProgressScreen } from "../features/practice/ProgressScreen";
import { DocsScreen } from "../features/docs/DocsScreen";
import { DocReviewScreen } from "../features/docs/DocReviewScreen";
import { MistakesScreen } from "../features/diagnosis/MistakesScreen";
import { LearningScreen } from "../features/learning/LearningScreen";
import { AccountScreen } from "../features/account/AccountScreen";
import { OptlabScreen } from "../features/optlab/OptlabScreen";
import { OptlabResultScreen } from "../features/optlab/OptlabResultScreen";
import { PracticeScreen } from "../features/practice/PracticeScreen";
import { PracticeSessionScreen } from "../features/practice/PracticeSessionScreen";
import { QuestionBankScreen } from "../features/practice/QuestionBankScreen";
import { RoomsScreen } from "../features/rooms/RoomsScreen";
import { DashboardScreen } from "../features/dashboard/DashboardScreen";
import { OnboardingScreen } from "../features/onboarding/OnboardingScreen";
import { ProfileProvider, useProfile } from "../features/profile/ProfileProvider";
import { makeStyles, useTheme, spacing } from "../theme";
import { useMemo } from "react";
import type { AppStackParams, AuthStackParams } from "./types";

const AuthStack = createNativeStackNavigator<AuthStackParams>();
const AppStack = createNativeStackNavigator<AppStackParams>();


function Message({ text, action }: { text: string; action: { title: string; onPress: () => void } }) {
  const styles = useStyles();
  return (
    <View style={styles.message}>
      <Text style={styles.messageText}>{text}</Text>
      <Button title={action.title} onPress={action.onPress} />
    </View>
  );
}

/** Signed-in area. Students without a workspace see only onboarding. */
function SignedIn() {
  const styles = useStyles();
  const { profile, error, loading, reload } = useProfile();
  const { signOut } = useAuth();

  if (loading) return <FullScreenSpinner label="Loading your workspace…" />;
  if (error || !profile)
    return (
      <View style={styles.message}>
        <Text style={styles.messageText}>{error ?? "Could not load your profile."}</Text>
        <Button title="Try again" onPress={reload} />
        <Button title="Sign out" variant="secondary" onPress={() => void signOut()} />
      </View>
    );

  return (
    <AppStack.Navigator screenOptions={{ headerShown: false }}>
      {profile.workspace ? (
        <>
          <AppStack.Screen name="Dashboard" component={DashboardScreen} />
          <AppStack.Screen name="Onboarding" component={OnboardingScreen} />
          <AppStack.Screen name="Academics" component={AcademicsHomeScreen} />
          <AppStack.Screen name="Subjects" component={SubjectsScreen} />
          <AppStack.Screen name="Timetable" component={TimetableScreen} />
          <AppStack.Screen name="Assignments" component={AssignmentsScreen} />
          <AppStack.Screen name="Exams" component={ExamsScreen} />
          <AppStack.Screen name="Attendance" component={AttendanceScreen} />
          <AppStack.Screen name="Planner" component={PlannerScreen} />
          <AppStack.Screen name="PlannerTopics" component={PlannerTopicsScreen} />
          <AppStack.Screen name="PlannerAvailability" component={PlannerAvailabilityScreen} />
          <AppStack.Screen name="Rooms" component={RoomsScreen} />
          <AppStack.Screen name="Room" component={RoomScreen} />
          <AppStack.Screen name="Assistant" component={AssistantScreen} />
          <AppStack.Screen name="AssistantChat" component={AssistantChatScreen} />
          <AppStack.Screen name="Docs" component={DocsScreen} />
          <AppStack.Screen name="DocReview" component={DocReviewScreen} />
          <AppStack.Screen name="Mistakes" component={MistakesScreen} />
          <AppStack.Screen name="Learning" component={LearningScreen} />
          <AppStack.Screen name="Account" component={AccountScreen} />
          <AppStack.Screen name="Optlab" component={OptlabScreen} />
          <AppStack.Screen name="OptlabResult" component={OptlabResultScreen} />
          <AppStack.Screen name="Practice" component={PracticeScreen} />
          <AppStack.Screen name="PracticeBank" component={QuestionBankScreen} />
          <AppStack.Screen name="PracticeSession" component={PracticeSessionScreen} />
          <AppStack.Screen name="PracticeProgress" component={ProgressScreen} />
          <AppStack.Screen name="PracticeEvaluation" component={EvaluationScreen} />
          <AppStack.Screen name="PracticeCollections" component={CollectionsScreen} />
          <AppStack.Screen name="PracticePapers" component={PapersScreen} />
          <AppStack.Screen name="PracticePaper" component={PaperScreen} />
          <AppStack.Screen name="Coding" component={CodingScreen} />
          <AppStack.Screen name="CodingProblem" component={CodingProblemScreen} />
          <AppStack.Screen name="CodingHistory" component={CodingHistoryScreen} />
          <AppStack.Screen name="Insights" component={InsightsScreen} />
          <AppStack.Screen name="Career" component={CareerScreen} />
          <AppStack.Screen name="CareerDsa" component={CareerDsaScreen} />
          <AppStack.Screen name="CareerProjects" component={CareerProjectsScreen} />
          <AppStack.Screen name="CareerOpportunities" component={CareerOpportunitiesScreen} />
        </>
      ) : (
        <AppStack.Screen name="Onboarding" component={OnboardingScreen} />
      )}
    </AppStack.Navigator>
  );
}

export function RootNavigator() {
  const { colors, mode } = useTheme();
  const theme = useMemo(() => {
    const base = mode === "dark" ? DarkTheme : DefaultTheme;
    return { ...base, colors: { ...base.colors, background: colors.canvas, card: colors.surface, text: colors.ink, border: colors.line, primary: colors.brand700 } };
  }, [colors, mode]);
  const { state, retry } = useAuth();

  if (state.status === "loading") return <FullScreenSpinner label="Loading CampusOS…" />;
  if (state.status === "offline")
    return <Message text="Cannot reach the CampusOS server. You are still signed in; check your connection and try again." action={{ title: "Try again", onPress: retry }} />;

  return (
    <NavigationContainer theme={theme}>
      {state.status === "authenticated" ? (
        <ProfileProvider>
          <SignedIn />
        </ProfileProvider>
      ) : (
        <AuthStack.Navigator screenOptions={{ headerShown: false }}>
          <AuthStack.Screen name="Login" component={LoginScreen} />
          <AuthStack.Screen name="Register" component={RegisterScreen} />
        </AuthStack.Navigator>
      )}
    </NavigationContainer>
  );
}

const useStyles = makeStyles((colors) => ({
  message: { flex: 1, alignItems: "stretch", justifyContent: "center", gap: spacing.md, padding: spacing.lg, backgroundColor: colors.canvas },
  messageText: { color: colors.ink, fontSize: 16, textAlign: "center" },
}));
