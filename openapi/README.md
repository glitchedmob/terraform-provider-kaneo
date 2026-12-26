# API specifications

- `kaneo.openapi.json` is the unmodified [Kaneo 2.53.0 specification](https://github.com/usekaneo/kaneo/blob/v2.53.0/apps/docs/openapi.json). CI exercises the generated client against both supported endpoints of the version range.
- `kaneo.admin.openapi.yaml` contains the admin operations and models used by the provider, verified against Better Auth 1.7.14 in Kaneo 2.51.0 and 2.53.0. It describes the subset the provider uses, not every optional API field. Get/update responses are bare users, despite the published auth schema showing wrappers.
- `kaneo.overlay.yaml` corrects the upstream specification and includes the admin paths through external Path Item references. Their relative paths resolve beside `kaneo.openapi.json`.

The `AuthWorkspace` and `AuthAdminUser` models describe Better Auth responses separately from Kaneo's native workspace and admin endpoints. User deletion and email verification use the native API. The overlay renames two custom-field operations to avoid generated response type collisions.

Better Auth 1.7.14 takes update scope in `data.organizationId` and returns a bare team for create/update; remove returns `{"message":"Team removed successfully."}`. `OrganizationTeam` describes only the provider's required identity, scope, and name fields. The name pointer distinguishes missing/null from a valid empty string. Timestamps are deliberately not exposed; seeded teams may omit `updatedAt`. The overlay also scopes team membership operations and models only the user ID and role from the authenticated session.

Run `make generate` from the repository root. It uses the existing `oapi-codegen` tool twice:

1. `oapi-codegen.yaml` generates all client operations and operation-derived types in `internal/client/client.gen.go`.
2. `oapi-codegen.admin.yaml` generates the admin component models in `internal/client/admin.gen.go`.

Both outputs share the `client` package and one runtime API client. The second pass excludes operations tagged `admin` to avoid duplicate body/parameter types. `skip-prune` retains their component models.

When adding an admin endpoint, define it in the admin specification with the `admin` tag and add its Path Item reference to the overlay. Keep schema references local to the admin document. Regenerate and commit both generated files; the existing generated-client CI check detects drift.
