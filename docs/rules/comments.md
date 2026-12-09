# comments

- `command` is the command: `Patterns` is the checked argument (no empty or NUL pattern, none a flag
  or a loader query), `Run` prints each finding as `path:line:col: comments: <reason>` and exits 0,
  since the rule only reports, and `Classify` gives the failures their problems.
