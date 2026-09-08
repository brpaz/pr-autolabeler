# Managed labels sync (add and remove), not additive-only

A Managed Label is any label name that appears in the config's rules. On each run we considered two behaviors: only ever add labels when a rule matches (additive-only, never remove), or fully sync — also removing a Managed Label when its rule no longer matches.

We chose sync. Additive-only leaves stale labels behind once a PR changes shape (e.g. a follow-up push removes the frontend changes, but `area:frontend` stays forever), which misleads anyone triaging by label. Sync only ever touches labels that appear in the config — any label applied by a human or another tool, but absent from the config, is never added or removed. This makes the config the full and only source of truth for the set of labels it names, at the cost of the tool needing to re-evaluate and potentially remove labels on every run rather than only ever adding.
