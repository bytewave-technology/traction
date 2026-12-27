# Release with a feature flag

1. `list_flags`: is there one already?
2. `create_flag`. It is off everywhere. For a release, `temporary: true`. When customers are companies, set `hash_attribute` to `group:` and the group type, like `group:company`, so everyone in a company gets the same.
3. Put the flag in the code, with the old behavior when it is off. Ship the code.
4. Turn it on outside production with `set_flag_rollout`, and check with `test_flag`, which says why a person gets what they get.
5. In production, go up by steps: your team first (a rule), then 5%, 25%, 50%, 100%. It needs the flags:release permission. Between steps, look at `list_errors` and the numbers the feature should move.
6. Something wrong: `set_flag_rollout` with `enabled: false`, or `rollback_flag` to an earlier version.
7. At 100% for a while: take the flag out of the code, then `archive_flag`.

A condition reads the person's properties. To read those of their company, give it `"source": "group:company"`.

## How a value is decided

Off, then prerequisites, overrides, the first rule that matches, then the default rollout. People out of a rollout get `off_variant`. A person keeps their value while the percentage goes up.

## Your team first, then 10% of the pro plan

```json
{"flag":"new-checkout","environment":"production","enabled":true,"rollout_percent":0,"reason":"First step",
 "rules":[
  {"description":"Team","conditions":[{"property":"email","operator":"ends_with","value":"@example.com"}],"variant":"true"},
  {"description":"Pro","conditions":[{"property":"plan","operator":"equals","value":"pro"}],"variant":"true","rollout_percent":10}]}
```

Rules, overrides, prerequisites and schedule are replaced whole: read them with `get_flag` first and send all of them back.
