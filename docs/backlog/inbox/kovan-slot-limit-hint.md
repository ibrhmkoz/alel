# kovan: machine limit error comes raw from boxd

- **From:** orchestrator, 2026-12-05.
- **Evidence:** `kovan run flow-research agy -` failed with `kovan: ensure flow-research: boxd machine new flow-research --from-snapshot alel-base --delete-after 7d --label managed-by=petek: exit status 1: error: Without a payment method an organization can have 2 machines. ...` and a long Stripe checkout URL.
- **Concern:** other kovan errors end with a command hint. This one gives the whole boxd command line and a payment link. A hint like "machine limit reached: kovan rm NAME, or raise the limit in boxd" would tell the caller what to do.
