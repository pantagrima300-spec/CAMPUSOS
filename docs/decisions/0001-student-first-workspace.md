# ADR 0001: Student-first personal workspace instead of institutional tenancy

Status: accepted

## Context

The original specification modelled universities as tenants with memberships and roles, and mentioned future institutional
administration. The product owner later clarified that CampusOS is exclusively student-facing: it must work with no
university integration, approval, SSO, ERP or faculty accounts, and nothing may be presented as an official record.

## Decision

- Each student owns an independent workspace. Ownership (`user_id`) is the isolation boundary for private data.
- Universities, departments and programmes are shared reference metadata used to label a workspace. Students may add their
  own. `verified` never implies a partnership.
- No admin, faculty or institutional-approval workflows. Attendance and similar figures are personal calculations from
  student-entered data and are labelled as such.
- The `university_memberships` table from the early draft is not created. Anything shared between students (rooms,
  question banks) uses explicit sharing rows, not institution membership.

## Consequences

Simpler onboarding and no institutional dependency. Cross-user isolation tests replace cross-tenant tests, and the composite
foreign keys on reference data only keep that metadata consistent. If institutional integrations are ever wanted, they would be
a new, opt-in layer and a new ADR.
