# Changelog

## Unreleased

- Set the minimum supported self-hosted Kaneo version to 2.51.0. Upgrade Kaneo before upgrading the provider. Existing Terraform resource and import IDs are unchanged.
- Retain state when archives or lost permissions hide workspaces or invitations. Workspace member discovery now requires a workspace owner or an instance administrator with workspace membership. Confirming deletion of an inaccessible workspace requires `workspaces:read`.
- Delete users through Kaneo's admin API and honor explicit email verification after address changes.
- Reconcile missing tasks across board pages and read back deferred descriptions after writes.
- Resume batched workspace label deletion and handle rate limits.
- Document project key conflicts, suffixed column slugs, label cascades and current permissions.

## 0.1.0

- Initial release with email/password sign-in, eleven resources and five data sources.
