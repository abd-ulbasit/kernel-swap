# Working in this repository

This project changes the Linux kernel under a running Kubernetes node while its pods keep their memory.
Read [docs/DESIGN.md](docs/DESIGN.md) first.

## Safety

- kexec, CRIU and kernel changes happen only inside a throwaway QEMU machine started by `lab/vm.sh`. Never on the Mac, never in Colima.
- One machine at a time: at most 3 GiB and 4 CPUs.
- Pushing to this repository is fine. Nothing is posted in, or sent to, anyone else's project without the owner's yes.

## Tests

- A check counts only after it has failed. For every new check, show it catching a mistake planted on purpose, in the same change.
- Code that decides pass or fail also gets mutation tests. A change that survives gets a test or a written reason.
- Code that reads files or messages gets a fuzz test.
- A test that sometimes fails is a bug. Find the cause. Never retry until it is green.
- "The pod is Running" is not a pass. A pass needs the same process, the same memory checksum, the same connection and all CPUs.

## Code

- Plain Go, standard library first. Each new dependency needs its reason in the commit message. Lab scripts are Bash and Python.
- One job per package. A function fits on a screen. A file over about 300 lines needs splitting.
- Every package opens with a comment that says what it does, why it exists, and what would go wrong if it were wrong.
- Comments explain why. Names explain what.
- Errors say what was being done and with which input. No silent fallbacks.

## Changes and words

- Small commits. Say how it works, how you know, and what was not tested.
- Short sentences, everyday words, no em dashes.
- Every number comes from a file in this repository or a linked source. Never from memory.
- No secrets, personal details or home paths in files or logs.
- Credit earlier work by name and link. Say "not found in my search" with a date, never "first" or "only".
