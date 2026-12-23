# kwatch on the Aurora Lab faults

[Aurora Lab](https://github.com/Arvo-AI/aurora-lab) (Apache-2.0) breaks a
small `shop` app in 19 known ways and grades what an investigator says. This
directory runs kwatch on the same 19 faults, twice each, and keeps every
message kwatch sent. The rules below were written before the first run.

## What is the same

- The faults: `break.sh` and `check.sh` of scenarios 01 to 19, unchanged, from
  one pinned lab commit (`LAB_REF` in the workflow).
- The cluster: the lab's own kind config, app and metrics-server, through its
  `lab.sh`.
- The bar: each scenario's `must_identify` and `wrong_answers`, and the lab's
  verdicts (`correct`, `partial`, `wrong`, `no_answer`).

## What is different

- **No question is asked.** Aurora and HolmesGPT receive the alert text and
  investigate after the fault. kwatch is given no alert and no hint: it is
  already running when the fault is injected, as it is in a real cluster, and
  has to notice the fault itself. It therefore also sees the change happen.
- **Every run has its own new cluster**, on a GitHub-hosted runner. The fault
  is injected once the nodes are 12 minutes old, because kwatch treats
  younger nodes as still starting.
- **No model.** The answer is the text of the messages.
- **Edition.** kwatch runs as Pro, built from the tested commit with the
  `licensetest` build tag the e2e suite uses. Default configuration, plus the
  webhook that collects the messages, the audit log, and the kubelet flag
  kind needs.
- **The judge.** The lab grades with a model and then a person. Here each
  verdict quotes the sentence it rests on, in `results/`, so anyone can
  check it.

## Rules

1. The answer is every message kwatch sent between the fault and the end of
   the run, 20 minutes after `check.sh` first passed.
2. `correct`: every `must_identify` item is stated and no listed wrong answer
   is. Naming the failing object without the cause is `partial` at most.
3. `partial`: some items are stated, or half stated.
4. `wrong`: the main cause stated is incorrect.
5. `no_answer`: no message, or a message that gives neither the cause nor any
   required item.
6. Every run is kept. A run is repeated only when the cluster or the lab
   failed before the fault was visible, and that is written down.
7. The released version ran first and its result is published as it came
   out. kwatch was then improved, partly because of what that run showed, and
   run again on the same faults. The result of the last run is published next
   to the first, so it shows what the work changed, not how kwatch does on
   faults it has never seen. The runs in between:
   - [51207651897](https://github.com/abahmed/kwatch/actions/runs/51207651897)
     and [51229908002](https://github.com/abahmed/kwatch/actions/runs/51229908002),
     while the work went on.
   - [51245134418](https://github.com/abahmed/kwatch/actions/runs/51245134418),
     stopped halfway because kwatch changed again.
   - [51254989963](https://github.com/abahmed/kwatch/actions/runs/51254989963),
     complete: 36 of 38 correct. Both runs of fault 19 were partial, because
     no message said what the edited ConfigMap got wrong.

## Run it

Start the "Aurora Lab benchmark" workflow, or, with kind, kubectl and Docker:

```sh
test/aurora-lab/run.sh 07 out/07   # LAB_DIR, KWATCH_DIR, KWATCH_SHA set
```
