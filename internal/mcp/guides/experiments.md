# Run an A/B test

1. Write the hypothesis: what changes, for whom, which number moves, and why.
2. Metrics: `list_metrics`, or `create_metric`. One primary metric decides. Add guardrails: what must not get worse, like errors or cancellations.
3. `calculate_sample_size` with the metric. If it takes longer than the person can wait, test a bigger change or a metric closer to it. Agree on the duration now.
4. `create_flag` with one variant for each version, and put it in the code.
5. `create_experiment`: a draft. Then `set_experiment_status` with `start`, which turns the flag on. In production it needs flags:release.
6. Wait. Do not stop because the first days look good.
7. `get_experiment_results`.

## Reading the results

In this order, stopping at the first that fails:

1. Are people split as planned? A sample ratio mismatch (SRM) means something is broken: do not read the rest.
2. Are there enough people and days, as planned in step 3?
3. Did a guardrail get worse?
4. Is the primary metric's change significant, and what is its interval? An interval that contains zero is not a win. "Not significant" is not "no effect" either.
5. Secondary metrics and breakdowns give ideas, not decisions: with many of them, one looks good by chance.

Say the change with its interval, never alone. Then `ship_experiment` with the winner, or `set_experiment_status` with `conclude` to end without one. Remember to take the flag out of the code.
