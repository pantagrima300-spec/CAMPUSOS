# CampusOS

### Your university life. One intelligent workspace.

**CampusOS is a student-first academic productivity and learning platform designed to bring a student's entire university journey into one intelligent, organised workspace.**

Students upload their own academic information, including syllabi, notes, timetables, assignments, permitted previous-year question papers (PYQs), and learning resources. CampusOS transforms these materials into a structured environment for academic planning, personalised learning, collaboration, and progress tracking.

The platform is designed to work across universities and academic programmes without requiring institutional integrations.

---

## Table of Contents

1. [What is CampusOS?](#1-what-is-campusos)
2. [The Problem](#2-the-problem)
3. [Product Philosophy](#3-product-philosophy)
4. [Core Features](#4-core-features)
5. [System Architecture](#5-system-architecture)
6. [Application Data Flow](#6-application-data-flow)
7. [Database Architecture](#7-database-architecture)
8. [API Architecture](#8-api-architecture)
9. [Frontend Architecture](#9-frontend-architecture)
10. [Authentication and Security](#10-authentication-and-security)
11. [Technology Stack](#11-technology-stack)
12. [Repository Structure](#12-repository-structure)
13. [Local Development Setup](#13-local-development-setup)
14. [Environment Variables](#14-environment-variables)
15. [Testing and Quality Assurance](#15-testing-and-quality-assurance)
16. [Implementation Status](#16-implementation-status)
17. [Development Roadmap](#17-development-roadmap)
18. [Design and Engineering Principles](#18-design-and-engineering-principles)
19. [Documentation](#19-documentation)
20. [Contributing](#20-contributing)
21. [Project Status and Disclaimer](#21-project-status-and-disclaimer)

---

# 1. What is CampusOS?

CampusOS is a personal academic operating environment built around the way students actually study, organise, collaborate, and develop throughout university.

Traditional academic platforms generally focus on institutional administration. CampusOS takes a different approach: it focuses entirely on the individual student.

Every student creates their own academic workspace by providing their own information.

### The CampusOS approach

- Upload your syllabus.
- Organise subjects and academic resources.
- Maintain your personal timetable.
- Track assignments and deadlines.
- Organise examination preparation.
- Practise using syllabus-relevant questions.
- Collaborate through study rooms.
- Analyse learning progress.
- Build a structured academic journey.

The objective is to reduce fragmentation between academic resources, productivity tools, learning platforms, and personal progress trackers.

### What CampusOS is NOT

CampusOS is **not a university ERP or institutional management system**.

It does not depend on:

- University APIs.
- Institutional database access.
- University SSO.
- Faculty accounts.
- Institutional administrators.
- Official university academic records.

CampusOS is independently operated by students for students.

Its architecture is designed around user-provided information rather than institution-controlled information.

---

# 2. The Problem

University students frequently manage their academic lives across disconnected platforms.

| Problem | CampusOS direction |
|---|---|
| Syllabi are scattered across documents | Structured syllabus organisation |
| Notes are distributed across folders | Centralised academic resources |
| Deadlines are difficult to track | Personal academic planning |
| Examination preparation lacks structure | Syllabus-oriented preparation |
| PYQs are difficult to organise | Structured question practice |
| Students struggle to identify weak topics | Learning analytics |
| Group study lacks coordination | Collaborative study rooms |
| Academic progress is fragmented | Unified progress tracking |

### Our central idea

Instead of making students adapt to another disconnected academic application, CampusOS aims to create one workspace that adapts to the academic information students already possess.

---

# 3. Product Philosophy

CampusOS follows five foundational principles.

**1. Student-first architecture**

The student is the primary owner and user of the academic workspace.

**2. Bring-your-own-data**

Students provide their own academic documents, resources, and schedules.

**3. University-independent**

The platform should remain useful regardless of the university, department, academic programme, or curriculum.

**4. Personalised learning**

Learning recommendations should increasingly reflect a student's syllabus, practice history, and demonstrated understanding.

**5. Extensible engineering**

The architecture should support additional modules without requiring the entire platform to be redesigned.

---

# 4. Core Features

The following describes the product scope. Individual feature implementation must be verified against the current source code before being marked complete.

| Module | Purpose | Intended capabilities |
|---|---|---|
| Personal Dashboard | Central academic overview | Subjects, tasks, progress and upcoming deadlines |
| Academic Workspace | Organise academic information | Subjects, semesters, syllabus and resources |
| Smart Study Planner | Structure examination preparation | Study schedules and topic prioritisation |
| Document Intelligence | Work with uploaded material | Document organisation and content extraction |
| AI Study Assistant | Academic assistance | Context-aware explanations and document-based responses |
| Study Rooms | Collaborative learning | Group study and shared academic discussions |
| PracticeLab | Structured question practice | Topic-wise questions and practice history |
| PYQ Intelligence | Examination-oriented preparation | Previous-paper organisation and topic mapping |
| Learning Analytics | Understand academic progress | Strengths, weaknesses and performance trends |
| Opportunity Hub | Career development | Internships, opportunities and preparation resources |

### PracticeLab: A central learning component

PracticeLab is envisioned as a structured practice environment inspired by modern coding and problem-solving platforms.

Its intended functionality includes:

- Department-wise learning paths.
- Subject-wise organisation.
- Topic-based practice.
- Questions linked to permitted PYQ material.
- Difficulty classification.
- Practice history.
- Topic-level performance analysis.
- Personalised recommendations.

The objective is to move beyond simply displaying questions and create a system that helps students understand their learning progress.

---

# 5. System Architecture

CampusOS is intended to follow a modular application architecture.

The following is the architectural target, not a claim that every component is already implemented or deployed.

### High-level architecture

```mermaid
flowchart TB
    U[Student]

    subgraph CLIENTS["Client Applications"]
        W[Web Application]
        M[Mobile Application]
    end

    subgraph CONTRACTS["Shared Contracts"]
        Z[Validation and API Contracts]
    end

    subgraph BACKEND["Backend Application"]
        API[HTTP API]
        AUTH[Authentication]
        WS[Workspace Module]
        DOC[Document Module]
        STUDY[Study and Practice Modules]
        COLLAB[Collaboration Module]
    end

    subgraph DATA["Data Layer"]
        DB[(PostgreSQL)]
        V[(Vector Storage - if enabled)]
        FILES[Document Storage]
    end

    U --> W
    U --> M
    W --> Z
    M --> Z
    W --> API
    M --> API
    API --> AUTH
    API --> WS
    API --> DOC
    API --> STUDY
    API --> COLLAB
    AUTH --> DB
    WS --> DB
    DOC --> DB
    DOC --> FILES
    STUDY --> DB
    COLLAB --> DB
    DOC -. Retrieval, if implemented .-> V
```

### Architectural responsibilities

| Layer | Responsibility |
|---|---|
| Web Client | Browser-based student experience |
| Mobile Client | Mobile academic workspace |
| Shared Contracts | Consistent request and response validation |
| Backend | Business logic and application services |
| Authentication | User identity and access control |
| Database | Structured academic and application data |
| Document Storage | Uploaded academic resources |
| AI/Retrieval Layer | Contextual academic assistance, if implemented |

### Modular monolith approach

A modular monolith is the intended architectural direction.

Rather than introducing distributed services prematurely, related functionality can be organised into independently maintainable backend modules.

Potential module boundaries include:

- Identity and authentication.
- Student profiles.
- Academic workspace.
- Subjects and semesters.
- Timetable and tasks.
- Documents.
- Study planning.
- PracticeLab.
- Collaboration.
- AI assistance.
- Analytics.

This approach provides clear separation of responsibilities while avoiding unnecessary distributed-system complexity.

---

# 6. Application Data Flow

This section explains the intended lifecycle of academic information.

These are conceptual workflows; actual endpoint names, handlers, database operations, and implementation details must be verified against the repository.

## 6.1 Student registration and authentication

```mermaid
flowchart TD
    A[Student opens CampusOS]
    B[Registration or Login]
    C[Frontend validation]
    D[Authentication API]
    E[Credential validation]
    F{Valid credentials?}
    G[Create or verify account]
    H[Issue authentication session]
    I[Return authentication response]
    J[Open personal dashboard]
    K[Display authentication error]

    A --> B --> C --> D --> E --> F
    F -->|Yes| G --> H --> I --> J
    F -->|No| K
```

Intended lifecycle:

1. Student submits registration or login details.
2. Frontend validates the input.
3. Request is sent to the authentication service.
4. Backend validates the credentials.
5. Account information is retrieved or created.
6. Authentication state is established.
7. Frontend updates its authenticated state.

## 6.2 Personal academic workspace

```mermaid
flowchart TD
    A[Student signs in]
    B[Open academic workspace]
    C{Workspace exists?}
    D[Create personal workspace]
    E[Retrieve workspace information]
    F[Organise academic information]
    G[Save changes]
    H[Persist user-owned data]
    I[Update dashboard]

    A --> B --> C
    C -->|No| D --> F
    C -->|Yes| E --> F
    F --> G --> H --> I
```

A workspace is intended to organise:

- Academic programme.
- Department.
- Semester.
- Subjects.
- Study resources.
- Timetable.
- Assignments.
- Examination information.

## 6.3 Academic task management

```mermaid
flowchart TD
    A[Student opens academic planner]
    B[Creates or edits a task]
    C[Frontend validation]
    D[Backend request]
    E[Ownership and input validation]
    F[Business logic]
    G[(Database)]
    H[Response]
    I[Dashboard refresh]

    A --> B --> C --> D --> E --> F --> G --> H --> I
```

## 6.4 Document processing

The intended document intelligence workflow is:

```mermaid
flowchart TD
    A[Student uploads document]
    B[File validation]
    C[Upload processing]
    D[Document storage]
    E[Metadata management]
    F[Text extraction]
    G{Extraction successful?}
    H[Structured document content]
    I[Processing status and error]
    J[Document available in workspace]

    A --> B --> C --> D --> E --> F --> G
    G -->|Yes| H --> J
    G -->|No| I
```

Document processing capabilities depend on the actual extraction and storage services implemented.

## 6.5 Syllabus-based study planning

```mermaid
flowchart TD
    A[Student provides syllabus]
    B[Document processing]
    C[Identify subjects and topics]
    D[Student reviews extracted information]
    E[Organise topic structure]
    F[Set academic priorities]
    G[Create study plan]
    H[Track learning progress]
```

This workflow is a product direction, not proof of an existing automated syllabus extraction engine.

## 6.6 AI study assistance

The intended future architecture:

```mermaid
flowchart TD
    A[Student asks a question]
    B[Identify academic context]
    C[Retrieve permitted relevant material]
    D[Construct contextual prompt]
    E[AI response generation]
    F[Return explanation]
    G[Student feedback]
```

AI responses should distinguish information grounded in uploaded material from general explanations.

## 6.7 PracticeLab

```mermaid
flowchart TD
    A[Student selects subject]
    B[Selects topic]
    C[Receives available questions]
    D[Submits an answer]
    E[Answer evaluation]
    F[Store practice history]
    G[Update topic performance]
    H[Future recommendation]
```

The evaluation and recommendation methods depend on the implemented question types and grading logic.

---

# 7. Database Architecture

The database is the foundation of the personal academic workspace.

The final database design must be documented from actual SQL migrations rather than inferred from frontend components or planned modules.

### Conceptual entity organisation

```mermaid
erDiagram
    USER ||--o| PROFILE : has
    USER ||--o{ WORKSPACE : owns
    WORKSPACE ||--o{ SEMESTER : organises
    SEMESTER ||--o{ SUBJECT : contains
    SUBJECT ||--o{ RESOURCE : references
    WORKSPACE ||--o{ TASK : tracks
    WORKSPACE ||--o{ DOCUMENT : stores
```

**Important:** This is an illustrative target data model, not a verified representation of the current PostgreSQL schema. Remove or revise entities and relationships that do not exist in migrations.

### Data ownership

The intended ownership model follows these principles:

- Every student's personal workspace is associated with that student.
- Academic resources belong to their appropriate workspace or subject.
- Operations must verify ownership before returning or modifying private information.
- Relationships should be enforced using database constraints where appropriate.
- Database migrations should evolve the schema in a controlled and reviewable manner.

### Database documentation

The complete database reference should include:

| Area | Documentation requirement |
|---|---|
| Identity | User and profile entities |
| Workspace | Workspace ownership |
| Academics | Semesters, subjects and resources |
| Tasks | Deadlines and assignments |
| Documents | Metadata and storage references |
| Collaboration | Membership and room relationships |
| Learning | Practice history and progress |
| AI | Retrieval metadata and vector data, if implemented |

Refer to [`docs/data-model.md`](docs/data-model.md) for the detailed schema when available.

---

# 8. API Architecture

CampusOS uses an API-oriented architecture intended to support multiple client applications.

The backend is responsible for:

- Authentication.
- Request validation.
- Business logic.
- Authorisation.
- Data persistence.
- Response generation.
- Error handling.

### API request lifecycle

```mermaid
flowchart TD
    A[Web or Mobile Client]
    B[HTTP Request]
    C[Router]
    D[Middleware]
    E[Authentication]
    F[Request Validation]
    G[Application Handler]
    H[Business Service]
    I[Database Access]
    J[Response]
    K[Frontend State Update]

    A --> B --> C --> D --> E --> F --> G --> H --> I --> J --> K
```

### Endpoint documentation

The following table should be populated directly from the actual route registrations and handlers.

| Method | Endpoint | Purpose | Authentication | Status |
|---|---|---|---|---|
| — | To be verified from source | — | — | Audit required |

No endpoint names are assumed in this documentation.

### Shared API contracts

Shared contracts are intended to reduce inconsistencies between web and mobile clients.

Their responsibilities include:

- Request structure validation.
- Response type consistency.
- Reusable data models.
- Validation error consistency.
- Safer client-server integration.

---

# 9. Frontend Architecture

## 9.1 Web application

The web application is the primary browser-based interface for CampusOS.

Its intended responsibilities include:

- Dashboard rendering.
- Navigation.
- Academic workspace management.
- Form handling.
- API communication.
- Document interaction.
- Study planning.
- Progress visualisation.

## 9.2 Mobile application

The mobile application extends the academic workspace to mobile devices.

Its intended responsibilities include:

- Mobile navigation.
- Authentication persistence.
- Academic dashboard.
- Task management.
- Document access.
- Study resources.
- Mobile-friendly interactions.

Mobile functionality and device compatibility must be verified separately from web functionality.

## 9.3 Shared contracts

Where supported by the implementation, shared contracts should ensure that both clients follow the same API definitions.

```mermaid
flowchart TD
    A[Shared API Contracts]
    B[Web Application]
    C[Mobile Application]
    D[Backend API]

    A --> B
    A --> C
    B --> D
    C --> D
```

This reduces duplicated validation logic and helps maintain consistency across clients.

---

# 10. Authentication and Security

Security is essential because CampusOS handles personal academic information.

### Security principles

**Authentication**
- Validate user identity.
- Protect authenticated routes.
- Handle session expiration appropriately.

**Authorisation**
- Verify workspace ownership.
- Restrict access to private academic information.
- Prevent unauthorised resource modification.

**Password security**
- Never store plaintext passwords.
- Use an appropriate password-hashing algorithm.
- Never expose authentication secrets.

**Document security**
- Validate uploaded files.
- Restrict access to private documents.
- Avoid exposing internal storage paths.
- Apply appropriate file-size and content restrictions.

**Environment security**
- Keep secrets outside source control.
- Use environment variables.
- Maintain safe example configurations.
- Rotate exposed credentials.

### Security verification matrix

| Security area | Verification |
|---|---|
| Password hashing | Inspect authentication implementation |
| Token/session handling | Inspect authentication code |
| Route protection | Inspect middleware |
| Ownership validation | Inspect handlers and database queries |
| Upload validation | Inspect document handlers |
| CORS | Inspect backend configuration |
| Rate limiting | Inspect middleware |
| Secret management | Inspect environment configuration |
| Code execution isolation | Verify whether a runner exists |

Recommended protections must not be confused with already implemented protections.

---

# 11. Technology Stack

The following table describes the intended architectural technology areas. Exact dependency versions and active usage should be confirmed against the repository manifests.

| Layer | Technology | Responsibility |
|---|---|---|
| Web | React | Web application interface |
| Web tooling | Vite | Development and build tooling |
| Mobile | React Native | Mobile application |
| Mobile tooling | Expo | Mobile development workflow |
| Language | TypeScript | Typed frontend development |
| Backend | Go | Backend application |
| HTTP routing | chi | HTTP route management |
| Database access | pgx | PostgreSQL communication |
| Database | PostgreSQL | Structured data persistence |
| Validation | Zod | Shared contract validation |
| Vector search | pgvector | Vector similarity search, if enabled |
| Infrastructure | Docker | Containerised development |
| CI | GitHub Actions | Automated repository workflows |

---

# 12. Repository Structure

The repository is organised around application, service, shared-package, documentation and infrastructure boundaries.

The following is a high-level structural overview; exact nested paths should be reconciled with the current repository tree.

```text
CAMPUSOS/
│
├── apps/
│   ├── web/
│   └── mobile/
│
├── services/
│   └── backend/
│
├── packages/
│   └── shared/
│
├── docs/
│   ├── architecture.md
│   ├── data-model.md
│   ├── security.md
│   ├── testing.md
│   ├── implementation-status.md
│   └── decisions/
│
├── infra/
│
├── .github/
│   └── workflows/
│
├── README.md
└── ...
```

### Directory responsibilities

| Directory | Responsibility |
|---|---|
| `apps/` | Client applications |
| `apps/web/` | Browser application |
| `apps/mobile/` | Mobile application |
| `services/` | Backend services |
| `packages/` | Shared application packages |
| `docs/` | Technical documentation |
| `infra/` | Infrastructure configuration |
| `.github/workflows/` | CI/CD automation |

---

# 13. Local Development Setup

The instructions below provide the development workflow structure. Exact commands must be checked against the repository's package scripts, Go modules, Docker configuration and migration tooling before being treated as verified.

**Quickest way to run it on one Windows computer:** `scripts\demo.ps1` starts the database, API and website (see [docs/demo.md](docs/demo.md)); `scripts\demo-stop.ps1` stops them.

## Prerequisites

Potential development requirements:

- Git.
- Go.
- Node.js.
- npm or the package manager specified by the lockfile.
- Docker Desktop.
- PostgreSQL, if running outside Docker.
- Expo-compatible mobile development environment.

## Step 1: Clone the repository

```powershell
git clone https://github.com/pantagrima300-spec/CAMPUSOS.git

cd CAMPUSOS
```

## Step 2: Inspect project configuration

```powershell
Get-ChildItem
```

Check:

- Root package configuration.
- Go module files.
- Docker Compose configuration.
- Environment examples.
- Database migrations.
- Development scripts.

## Step 3: Configure environment variables

Create local environment files using the provided examples.

```powershell
Copy-Item .env.example .env
```

The actual environment-file locations must be checked before executing this command.

Never commit real credentials.

## Step 4: Install frontend dependencies

Use the package manager and workspace commands specified by the repository.

For an npm-based project, the general installation command is:

```powershell
npm install
```

## Step 5: Start the database

If the repository provides a Docker Compose database configuration, use its documented service name.

```powershell
docker compose up -d
```

## Step 6: Start the backend

From the backend directory:

```powershell
go run .
```

This is a generic Go startup command. Confirm the actual entry-point directory before execution.

## Step 7: Start the web application

Use the web application's configured development script.

For a typical Vite application:

```powershell
npm run dev
```

## Step 8: Start the mobile application

For a typical Expo application:

```powershell
npx expo start
```

## Step 9: Run tests

Use the actual test scripts and Go test configuration.

A standard Go test invocation is:

```powershell
go test ./...
```

### Development verification

Before considering a local setup successful, verify:

- Database connectivity.
- Backend startup.
- API health response.
- Web application startup.
- Mobile bundling.
- Authentication flow.
- Database migrations.
- Automated test execution.

---

# 14. Environment Variables

Environment variables should be documented from the repository's actual `.env.example` files.

The following table defines the documentation format.

| Variable | Purpose | Required | Sensitive |
|---|---|---|---|
| Database connection | Database connectivity | To verify | Yes |
| Authentication secret | Authentication security | To verify | Yes |
| Application environment | Runtime configuration | To verify | No |
| API port | Backend networking | To verify | No |
| CORS configuration | Client access policy | To verify | No |
| Document storage settings | File storage configuration | To verify | Depends |
| AI provider configuration | AI integration | To verify | Yes, if applicable |

Never publish actual credentials or private tokens in documentation.

---

# 15. Testing and Quality Assurance

Testing should cover individual application modules and their interactions.

### Testing areas

| Testing category | Objective |
|---|---|
| Backend unit tests | Verify business logic |
| API tests | Verify request and response behaviour |
| Database integration tests | Verify persistence |
| Authentication tests | Verify access control |
| Contract tests | Verify shared API definitions |
| Web component tests | Verify UI behaviour |
| Mobile tests | Verify mobile functionality |
| Build checks | Verify application compilation |
| Race tests | Detect Go concurrency issues |

### Go testing

```powershell
go test ./...
```

### Race detection

```powershell
go test -race ./...
```

### Frontend checks

The following are common checks, subject to the scripts actually existing:

```powershell
npm run lint
npm run typecheck
npm run build
```

### Testing status

A test file existing does not establish that the test passes.

Documentation should distinguish:

- Test implemented.
- Test executed.
- Test passed.
- Test requiring external infrastructure.
- Test requiring physical device verification.

---

# 16. Implementation Status

CampusOS should maintain a transparent distinction between development progress and verified functionality.

| Area | Scope | Status |
|---|---|---|
| Product foundation | Student-first architecture | Product direction established |
| Web application | Browser-based interface | Repository audit required |
| Mobile application | Expo-based application | Repository audit required |
| Backend | Go application | Repository audit required |
| Shared contracts | API validation | Repository audit required |
| Authentication | Registration and login | Repository audit required |
| Academic workspace | Personal academic data | Repository audit required |
| Documents | Upload and processing | Repository audit required |
| Study planner | Personal study organisation | Repository audit required |
| Study Rooms | Collaborative learning | Repository audit required |
| AI assistant | Contextual academic assistance | Repository audit required |
| PracticeLab | Structured question practice | Repository audit required |
| Learning analytics | Progress and weakness analysis | Repository audit required |

### Understanding implementation maturity

CampusOS uses four important distinctions:

**Implemented:** The relevant functionality exists in application code.

**Tested:** The functionality has been exercised through appropriate tests.

**Device-verified:** The functionality has been tested on its intended physical or simulated device environment.

**Production-ready:** The functionality has undergone appropriate security, reliability, performance and deployment validation.

These terms should never be treated as interchangeable.

---

# 17. Development Roadmap

The roadmap represents the intended direction of CampusOS. It does not imply that these modules are currently implemented.

## Phase 1 — Platform Foundation

- Core application architecture.
- Identity and authentication.
- Personal student workspace.
- Initial web and mobile structure.
- Shared API contracts.

## Phase 2 — Academic Workspace

- Subject organisation.
- Semester management.
- Personal timetable.
- Assignment tracking.
- Academic resource management.
- Document uploads.

## Phase 3 — Learning Infrastructure

- Document intelligence.
- Syllabus organisation.
- Topic-based learning structures.
- Study planning.
- Study Rooms.

## Phase 4 — Intelligent Learning

- AI Study Assistant.
- Context-aware document retrieval.
- PYQ Intelligence.
- Advanced PracticeLab.
- Topic-level performance analysis.

## Phase 5 — Adaptive Learning

- Adaptive Learning Engine.
- Personalised question recommendations.
- AI-assisted error diagnosis.
- Academic Knowledge Graph.
- Learning analytics.

## Phase 6 — Career and Research Ecosystem

- Placement Preparation.
- Opportunity Hub.
- Technical learning pathways.
- Research-oriented learning analytics.
- Advanced optimisation experiments.

## Phase 7 — Production Hardening

- Security reviews.
- Performance optimisation.
- Accessibility improvements.
- Mobile compatibility.
- Reliability testing.
- Deployment automation.

---

# 18. Design and Engineering Principles

CampusOS follows an engineering philosophy centred on maintainability, extensibility and student ownership.

### 18.1 Student-first architecture

Academic information belongs to the individual student's workspace, not an institution-controlled ERP hierarchy.

### 18.2 Personal data ownership

Students should have appropriate control over their uploaded academic resources and personal workspace information.

### 18.3 Modular backend design

Functional boundaries should remain clear, allowing independent development and testing of application modules.

### 18.4 Shared contracts

Client applications should use consistent API definitions and validation rules.

### 18.5 University independence

Academic structures should support variation across universities, departments, programmes and semesters.

### 18.6 Privacy by design

Access control and ownership validation should be foundational architectural considerations rather than late-stage additions.

### 18.7 Evidence-based learning intelligence

Recommendations should be informed by actual student activity, practice results and available academic material.

---

# 19. Documentation

Technical documentation should evolve alongside the implementation.

| Document | Purpose |
|---|---|
| [Architecture](docs/architecture.md) | System architecture and component responsibilities |
| [Data Model](docs/data-model.md) | Database structure and relationships |
| [Security](docs/security.md) | Security architecture and controls |
| [Testing](docs/testing.md) | Testing methodology |
| [Implementation Status](docs/implementation-status.md) | Current development progress |
| [Architecture Decisions](docs/decisions/) | Architectural decisions and their rationale |

Only documentation files present in the repository should be linked in the final verified version.

---

# 20. Contributing

CampusOS is intended to evolve through structured engineering contributions.

Contributors should:

1. Understand the existing architecture before making changes.
2. Review relevant architecture decision records.
3. Follow existing coding conventions.
4. Maintain shared API contract consistency.
5. Add appropriate tests for new functionality.
6. Avoid introducing unnecessary dependencies.
7. Document significant architectural changes.
8. Verify that existing functionality is not unintentionally affected.

### Suggested contribution workflow

```mermaid
flowchart TD
    A[Understand Existing Architecture]
    B[Identify Required Change]
    C[Review Related Modules]
    D[Implement Change]
    E[Add or Update Tests]
    F[Run Relevant Checks]
    G[Document Changes]
    H[Submit for Review]

    A --> B --> C --> D --> E --> F --> G --> H
```

Follow the repository's existing contribution and review policies where defined.

---

# 21. Project Status and Disclaimer

CampusOS is an independently developed student productivity and learning platform.

It is designed to help students organise their academic information, manage their learning activities and develop a more structured university experience.

CampusOS is not an official university platform, university ERP, institutional academic record system or university-endorsed service.

Academic information supplied by students is personal workspace information and should not be interpreted as an official institutional record.

The project is being developed with an emphasis on modular engineering, extensibility, privacy and intelligent learning experiences.

---

## Project Vision

**One student. One academic workspace. An entire university journey, organised.**

CampusOS aims to make academic organisation more accessible, learning more structured, and student productivity more intelligent.

