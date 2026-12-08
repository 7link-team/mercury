# CLAUDE

same as [./AGENTS.md](./AGENTS.md)

## Issue tracking

- Use the top of `MEMORY.md` as the source of truth for progress. Keep this file for rules.
- Add or update items when the user supplies a requirement, correction, or decision. Merge related items and preserve acceptance criteria.
- Give each item a stable ID, status, description, and next step or evidence. Use Pending, In progress, Pending verification, Complete, Blocked, or Cancelled. Track code completion, acceptance, pushes, and deployments independently.
- Check the list at start, after new input, when results change, at delivery, and after restoring context. Mark only running work as in progress. For a blocker, record its cause and the condition that clears it.
- Reopen items when the user reports a remaining problem. Verify the current revision against the current acceptance criteria.
- After a phase passes acceptance, combine completed items into a delivery record with the revision, evidence, deployment scope, and outstanding gaps. Keep unfinished requirements and active constraints.
- Merge obsolete checkpoints while preserving user data and original evidence. Maintain one progress list and keep it concise.
- Keep the list in English. Updating it does not authorize a release.
