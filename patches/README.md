# Patches

Both change other people's programs and carry the licence of the file they change, not the licence of this repository.

| Patch | Changes | Licence |
|---|---|---|
| `qemu-11.1.3-hvf-cpu-on.patch` | `target/arm/arm-powerctl.c` of [QEMU](https://www.qemu.org) 11.1.3 | GPL 2.0 or later |
| `criu-4.3.1-window.patch` | `soccr/soccr.c` of [CRIU](https://criu.org) 4.3.1 | GPL 2.0 |

What they fix is in [docs/FINDINGS.md](../docs/FINDINGS.md). Both faults are reported: [CRIU 3623](https://github.com/checkpoint-restore/criu/issues/3623), [QEMU 5329](https://gitlab.com/qemu-project/qemu/-/work_items/5329). Neither patch has been reviewed by the project it changes.
