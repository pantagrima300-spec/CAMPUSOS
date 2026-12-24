import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import { AppShell } from "./components/AppShell";
import { ErrorBanner } from "./components/ui";
import { useAuth } from "./features/auth/AuthProvider";
import { LoginPage, RegisterPage } from "./features/auth/AuthPages";
import { fetchProfile } from "./features/auth/auth";
import { AcademicsLayout } from "./features/academics/AcademicsLayout";
import { AssignmentsPage } from "./features/academics/AssignmentsPage";
import { AttendancePage } from "./features/academics/AttendancePage";
import { ExamsPage } from "./features/academics/ExamsPage";
import { OverviewPage } from "./features/academics/OverviewPage";
import { SubjectsPage } from "./features/academics/SubjectsPage";
import { TimetablePage } from "./features/academics/TimetablePage";
import { AvailabilityPage } from "./features/planner/AvailabilityPage";
import { PlanPage } from "./features/planner/PlanPage";
import { PlannerLayout } from "./features/planner/PlannerLayout";
import { TopicsPage } from "./features/planner/TopicsPage";
import { AssistantPage } from "./features/assistant/AssistantPage";
import { CodingLayout } from "./features/coding/CodingLayout";
import { HistoryPage } from "./features/coding/HistoryPage";
import { ProblemsPage } from "./features/coding/ProblemsPage";
import { SolvePage } from "./features/coding/SolvePage";
import { CareerLayout } from "./features/career/CareerLayout";
import { DsaPage } from "./features/career/DsaPage";
import { OpportunitiesPage } from "./features/career/OpportunitiesPage";
import { OverviewPage as CareerOverviewPage } from "./features/career/OverviewPage";
import { ProjectsPage } from "./features/career/ProjectsPage";
import { KnowledgePage } from "./features/knowledge/KnowledgePage";
import { InsightsPage } from "./features/insights/InsightsPage";
import { DocumentReviewPage } from "./features/docs/DocumentReviewPage";
import { DiagnosisPage } from "./features/diagnosis/DiagnosisPage";
import { LearningPage } from "./features/learning/LearningPage";
import { AccountPage } from "./features/account/AccountPage";
import { OptlabPage } from "./features/optlab/OptlabPage";
import { PracticeHome } from "./features/practice/PracticeHome";
import { PracticeLayout } from "./features/practice/PracticeLayout";
import { EvaluationPage } from "./features/practice/EvaluationPage";
import { ProgressPage } from "./features/practice/ProgressPage";
import { PyqPage } from "./features/practice/PyqPage";
import { QuestionBankPage } from "./features/practice/QuestionBankPage";
import { SessionPage } from "./features/practice/SessionPage";
import { RoomPage } from "./features/rooms/RoomPage";
import { RoomsPage } from "./features/rooms/RoomsPage";
import { Dashboard } from "./features/dashboard/Dashboard";
import { OnboardingPage } from "./features/onboarding/OnboardingPage";

function FullPageMessage({ children }: { children: ReactNode }) {
  return (
    <main className="mx-auto flex min-h-screen max-w-md items-center justify-center px-4 text-center text-ink-muted" role="status">
      {children}
    </main>
  );
}

/** Redirects signed-in users away from login/register. */
function PublicOnly({ children }: { children: ReactNode }) {
  const { state } = useAuth();
  if (state.status === "loading") return <FullPageMessage>Loading…</FullPageMessage>;
  if (state.status === "authenticated") return <Navigate to="/" replace />;
  return children;
}

/** Requires a session; supplies the profile to its child. */
function Protected({ render, requireWorkspace }: { render: (p: NonNullable<ReturnType<typeof useProfileData>["data"]>) => ReactNode; requireWorkspace: boolean }) {
  const { state } = useAuth();
  const profile = useProfileData(state.status === "authenticated");

  if (state.status === "loading") return <FullPageMessage>Loading…</FullPageMessage>;
  if (state.status === "anonymous") return <Navigate to="/login" replace />;
  if (profile.isPending) return <FullPageMessage>Loading your workspace…</FullPageMessage>;
  if (profile.isError || !profile.data)
    return (
      <main className="mx-auto max-w-md px-4 py-20">
        <ErrorBanner>We could not load your profile. Please refresh the page.</ErrorBanner>
      </main>
    );
  if (requireWorkspace && !profile.data.workspace) return <Navigate to="/onboarding" replace />;
  // Pages that need a workspace live inside the app frame; onboarding stands alone.
  return requireWorkspace ? <AppShell profile={profile.data}>{render(profile.data)}</AppShell> : render(profile.data);
}

function useProfileData(enabled: boolean) {
  return useQuery({ queryKey: ["profile"], queryFn: ({ signal }) => fetchProfile(signal), enabled });
}

function SubjectsRoute() {
  const profile = useProfileData(true);
  return <SubjectsPage defaultSemester={profile.data?.workspace?.semester ?? 1} />;
}

function NotFound() {
  return (
    <main className="mx-auto max-w-xl px-4 py-20 text-center">
      <h1 className="text-2xl font-bold">Page not found</h1>
      <p className="mt-2 text-ink-muted">That page does not exist.</p>
      <a href="/" className="mt-6 inline-block rounded-lg bg-brand-600 px-4 py-2 font-medium text-white hover:bg-brand-hover">
        Back to home
      </a>
    </main>
  );
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<PublicOnly><LoginPage /></PublicOnly>} />
      <Route path="/register" element={<PublicOnly><RegisterPage /></PublicOnly>} />
      <Route path="/onboarding" element={<Protected requireWorkspace={false} render={(p) => <OnboardingPage existing={p.workspace} />} />} />
      <Route path="/" element={<Protected requireWorkspace render={(p) => <Dashboard profile={p} />} />} />
      <Route path="/academics" element={<Protected requireWorkspace render={() => <AcademicsLayout />} />}>
        <Route index element={<OverviewPage />} />
        <Route path="subjects" element={<SubjectsRoute />} />
        <Route path="timetable" element={<TimetablePage />} />
        <Route path="assignments" element={<AssignmentsPage />} />
        <Route path="exams" element={<ExamsPage />} />
        <Route path="attendance" element={<AttendancePage />} />
      </Route>
      <Route path="/planner" element={<Protected requireWorkspace render={() => <PlannerLayout />} />}>
        <Route index element={<PlanPage />} />
        <Route path="topics" element={<TopicsPage />} />
        <Route path="availability" element={<AvailabilityPage />} />
      </Route>
      <Route path="/practice" element={<Protected requireWorkspace render={() => <PracticeLayout />} />}>
        <Route index element={<PracticeHome />} />
        <Route path="questions" element={<QuestionBankPage />} />
        <Route path="pyq" element={<PyqPage />} />
        <Route path="progress" element={<ProgressPage />} />
        <Route path="evaluation" element={<EvaluationPage />} />
        <Route path="session/:id" element={<SessionPage />} />
      </Route>
      <Route path="/documents" element={<Protected requireWorkspace render={() => <DocumentReviewPage />} />} />
      <Route path="/profile/learning" element={<Protected requireWorkspace render={() => <LearningPage />} />} />
      <Route path="/account" element={<Protected requireWorkspace={false} render={() => <AccountPage />} />} />
      <Route path="/mistakes" element={<Protected requireWorkspace render={() => <DiagnosisPage />} />} />
      <Route path="/optlab" element={<Protected requireWorkspace render={() => <OptlabPage />} />} />
      <Route path="/coding" element={<Protected requireWorkspace render={() => <CodingLayout />} />}>
        <Route index element={<ProblemsPage />} />
        <Route path="problem/:id" element={<SolvePage />} />
        <Route path="history" element={<HistoryPage />} />
      </Route>
      <Route path="/career" element={<Protected requireWorkspace render={() => <CareerLayout />} />}>
        <Route index element={<CareerOverviewPage />} />
        <Route path="dsa" element={<DsaPage />} />
        <Route path="projects" element={<ProjectsPage />} />
        <Route path="opportunities" element={<OpportunitiesPage />} />
      </Route>
      <Route path="/knowledge" element={<Protected requireWorkspace render={() => <KnowledgePage />} />} />
      <Route path="/insights" element={<Protected requireWorkspace render={() => <InsightsPage />} />} />
      <Route path="/assistant" element={<Protected requireWorkspace render={(p) => <AssistantPage displayName={p.user.display_name} />} />} />
      <Route path="/rooms" element={<Protected requireWorkspace render={() => <RoomsPage />} />} />
      <Route path="/rooms/:id" element={<Protected requireWorkspace render={() => <RoomPage />} />} />
      <Route path="*" element={<NotFound />} />
    </Routes>
  );
}
