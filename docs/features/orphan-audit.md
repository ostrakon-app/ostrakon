# Orphan audit

Operator procedure, not a user guide: it is not bundled into the web app. It lives in `docs/features/` because no row of the "Where to put docs" table in `.claude/rules/docs.md` covers operations runbooks.

## Context

Before BEC-178, deleting an organization (tenant) left its triggers and groups in the database: `owner_type = 'tenant'`, an `owner_id` that matches no tenant, and no foreign key on the polymorphic owner. The `audit orphans` command finds them and can remove them.

## Dry run (default)

Deletes nothing:

```bash
./api audit orphans
```

Output: one table per type (id, name, owner_id, event count, creation date), then the totals.

## Delete

After reading the dry run:

```bash
./api audit orphans --apply
```

- Deletes the triggers, groups, events and panes tied to them, in a single transaction (all or nothing).
- Prints what was deleted.
- Never touches personal triggers and groups (`owner_type = 'account'`).
- Never run `--apply` on a production or shared database without a backup and a prior dry run.

## Reference

- Command: `api/cmd/api/audit.go` (`audit orphans`, flag `--apply`), repository `OrphanAuditRepository` in `api/internal/adapter/storage/postgres`.
- Configuration: the command loads the same configuration as `serve` (`config.yaml` or `BECOUNTED_*` variables) and connects to that database.
