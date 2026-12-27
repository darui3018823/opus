# /// script
# requires-python = ">=3.10"
# dependencies = ["unicorn>=2.1,<3", "pyelftools"]
# ///
"""Run a static linux/arm64 Go test binary on another machine.

The arm64 code runs on the Unicorn CPU emulator; this script supplies the few
Linux system calls that the Go runtime needs. See README.md for the usage and
the limits.
"""

import os
import struct
import sys
import time

from elftools.common.exceptions import ELFError
from elftools.elf.elffile import ELFFile
from unicorn import (
    UC_ARCH_ARM64,
    UC_HOOK_INTR,
    UC_HOOK_MEM_INVALID,
    UC_MODE_ARM,
    Uc,
    UcError,
)
from unicorn.arm64_const import (
    UC_ARM64_REG_CPACR_EL1,
    UC_ARM64_REG_LR,
    UC_ARM64_REG_PC,
    UC_ARM64_REG_SP,
    UC_ARM64_REG_X0,
    UC_CPU_ARM64_MAX,
)

PAGE = 4096
STACK_BASE = 0x7F0000000000
STACK_SIZE = 1 << 20
MMAP_BASE = 0x7E0000000000
NEVER = 0xFFFFFFFFFFFF0000  # an address the code does not reach

# Exit codes of the emulator itself.
EXIT_DEADLOCK, EXIT_FAULT, EXIT_EXCEPTION = 97, 98, 99

ENOENT, EAGAIN, EINVAL, ENOSYS = -2, -11, -22, -38

MAP_FIXED = 0x10
SVC_EXCEPTION = 2

# arm64 Linux system call numbers.
SYS_WRITE = 64
SYS_EXIT = 93
SYS_EXIT_GROUP = 94
SYS_FUTEX = 98
SYS_NANOSLEEP = 101
SYS_CLOCK_GETTIME = 113
SYS_CLOCK_NANOSLEEP = 115
SYS_SCHED_GETAFFINITY = 123
SYS_SCHED_YIELD = 124
SYS_GETPID = 172
SYS_GETTID = 178
SYS_CLONE = 220
SYS_MMAP = 222
SYS_MADVISE = 233
SYS_GETRANDOM = 278
SYS_READ = 63
SYS_FCNTL = 25

MADV_DONTNEED = 4
MADV_DONTNEED_LOCKED = 24

# Calls that may report success without doing anything: close, epoll and
# signal setup, tgkill, prlimit, munmap, mprotect.
IGNORED = {57, 129, 130, 131, 132, 134, 135, 167, 215, 226, 261}
# There is no file system: openat, faccessat, readlinkat, newfstatat, fstat,
# getcwd, and epoll_create1, epoll_ctl and eventfd2.
NO_FILES = {17, 19, 20, 48, 56, 78, 79, 80}


def page_up(n):
    return (n + PAGE - 1) & ~(PAGE - 1)


class Thread:
    """A runtime thread. Threads run in turn, switching at system calls."""

    def __init__(self, tid):
        self.tid = tid
        self.context = None  # saved registers, None before the first run
        self.pc = 0
        self.wait = None  # futex address, "sleep", "dead", or None if ready
        self.wake = None  # time at which a wait ends by itself


class Emulator:
    def __init__(self, path, args):
        self.uc = Uc(UC_ARCH_ARM64, UC_MODE_ARM)
        self.uc.ctl_set_cpu_model(UC_CPU_ARM64_MAX)
        self.x = [UC_ARM64_REG_X0 + i for i in range(29)]
        self.mapped = set()
        self.next_map = MMAP_BASE
        self.exit_code = None
        self.reschedule = False

        with open(path, "rb") as f:
            try:
                elf = ELFFile(f)
            except ELFError:
                sys.exit(f"{path}: not an arm64 ELF binary")
            if elf["e_machine"] != "EM_AARCH64":
                sys.exit(f"{path}: not an arm64 ELF binary")
            for seg in elf.iter_segments():
                if seg["p_type"] == "PT_INTERP":
                    sys.exit(f"{path}: not static; build with CGO_ENABLED=0")
                if seg["p_type"] != "PT_LOAD":
                    continue
                start = seg["p_vaddr"]
                low = start & ~(PAGE - 1)
                self.map(low, page_up(start + seg["p_memsz"]) - low)
                self.uc.mem_write(start, seg.data())
            entry = elf["e_entry"]

        self.current = Thread(1000)
        self.current.pc = entry
        self.threads = [self.current]
        self.setup_stack([b"prog"] + [a.encode() for a in args])
        self.uc.reg_write(UC_ARM64_REG_CPACR_EL1, 3 << 20)  # enable NEON
        self.uc.hook_add(UC_HOOK_INTR, self.on_exception)
        self.uc.hook_add(UC_HOOK_MEM_INVALID, self.on_bad_access)

    def map(self, addr, size):
        """Map the pages of [addr, addr+size), zeroing those already mapped."""
        page, end = addr, addr + size
        while page < end:
            start = page
            if start in self.mapped:
                while page < end and page in self.mapped:
                    page += PAGE
                self.uc.mem_write(start, bytes(page - start))
            else:
                while page < end and page not in self.mapped:
                    self.mapped.add(page)
                    page += PAGE
                self.uc.mem_map(start, page - start)

    def zero(self, addr, size):
        """Zero mapped pages of [addr, addr+size), leaving them mapped."""
        page, end = addr & ~(PAGE - 1), page_up(addr + size)
        zeros = bytes(PAGE)
        while page < end:
            if page in self.mapped:
                self.uc.mem_write(page, zeros)
            page += PAGE

    def setup_stack(self, argv):
        self.map(STACK_BASE, STACK_SIZE)
        strings = STACK_BASE + STACK_SIZE - 0x4000
        pos = strings

        def put(b):
            nonlocal pos
            addr = pos
            pos += len(b) + 1
            if pos > STACK_BASE + STACK_SIZE:
                sys.exit("arguments too long")
            self.uc.mem_write(addr, b + b"\0")
            return addr

        # One P and no preemption signals: threads only switch at system calls.
        env = [
            b"GODEBUG=asyncpreemptoff=1",
            b"GOMAXPROCS=1",
            b"GOGC=" + os.environ.get("GOGC", "200").encode(),
            b"HOME=/",
        ]
        args = [put(a) for a in argv]
        envs = [put(e) for e in env]
        random = put(bytes(range(1, 17)))
        # AT_PAGESZ, AT_HWCAP (FP, ASIMD, ATOMICS), AT_RANDOM, AT_NULL.
        auxv = [6, PAGE, 16, 0x1 | 0x2 | 0x100, 25, random, 0, 0]
        words = [len(args), *args, 0, *envs, 0, *auxv]
        sp = (strings - 8 * len(words) - 64) & ~15
        self.uc.mem_write(sp, struct.pack(f"<{len(words)}Q", *words))
        self.uc.reg_write(UC_ARM64_REG_SP, sp)

    def read_timespec(self, addr):
        sec, nsec = struct.unpack("<qq", self.uc.mem_read(addr, 16))
        return sec + nsec * 1e-9

    def on_bad_access(self, uc, access, addr, size, value, _):
        pc, lr = uc.reg_read(UC_ARM64_REG_PC), uc.reg_read(UC_ARM64_REG_LR)
        print(
            f"memory fault: access {access} of {size} bytes at {addr:#x}, "
            f"pc {pc:#x}, lr {lr:#x}",
            file=sys.stderr,
        )
        return False

    def on_exception(self, uc, number, _):
        if number != SVC_EXCEPTION:
            pc = uc.reg_read(UC_ARM64_REG_PC)
            print(f"CPU exception {number} at pc {pc:#x}", file=sys.stderr)
            self.exit_code = EXIT_EXCEPTION
            uc.emu_stop()
            return
        call = uc.reg_read(UC_ARM64_REG_X0 + 8)
        args = [uc.reg_read(self.x[i]) for i in range(6)]
        if call == SYS_EXIT_GROUP:
            self.exit_code = args[0] & 255
            uc.emu_stop()
            return
        result = self.syscall(call, args)
        uc.reg_write(self.x[0], result & 0xFFFFFFFFFFFFFFFF)
        if self.reschedule:
            uc.emu_stop()

    def syscall(self, call, a):
        uc = self.uc
        if call == SYS_MMAP:
            addr, size, prot, flags = a[0], page_up(a[1]), a[2], a[3]
            if not flags & MAP_FIXED and (addr == 0 or addr & (PAGE - 1)):
                addr = self.next_map
                self.next_map += size + PAGE
            if prot != 0:
                self.map(addr, size)
            return addr
        if call == SYS_WRITE:
            os.write(1 if a[0] == 1 else 2, bytes(uc.mem_read(a[1], a[2])))
            return a[2]
        if call == SYS_EXIT:
            self.current.wait = "dead"
            self.reschedule = True
            return 0
        if call == SYS_CLONE:
            thread = Thread(1000 + len(self.threads))
            sp = uc.reg_read(UC_ARM64_REG_SP)
            uc.reg_write(self.x[0], 0)
            uc.reg_write(UC_ARM64_REG_SP, a[1])
            thread.context = uc.context_save()
            thread.pc = uc.reg_read(UC_ARM64_REG_PC)
            uc.reg_write(UC_ARM64_REG_SP, sp)
            self.threads.append(thread)
            return thread.tid
        if call == SYS_FUTEX:
            return self.futex(a)
        if call in (SYS_NANOSLEEP, SYS_CLOCK_NANOSLEEP):
            # clock_nanosleep(clock, flags, request, ...)
            request = a[0] if call == SYS_NANOSLEEP else a[2]
            self.current.wait = "sleep"
            self.current.wake = time.time() + self.read_timespec(request)
            self.reschedule = True
            return 0
        if call == SYS_SCHED_YIELD:
            self.reschedule = True
            return 0
        if call == SYS_CLOCK_GETTIME:
            now = time.time_ns()
            uc.mem_write(a[1], struct.pack("<qq", now // 10**9, now % 10**9))
            return 0
        if call == SYS_SCHED_GETAFFINITY:
            uc.mem_write(a[2], b"\1" + bytes(7))
            return 8
        if call == SYS_GETRANDOM:
            # Fixed bytes keep runs repeatable.
            uc.mem_write(a[0], bytes((i * 37 + 11) & 255 for i in range(a[1])))
            return a[1]
        if call == SYS_GETTID:
            return self.current.tid
        if call == SYS_GETPID:
            return 1000
        if call == SYS_FCNTL:
            return 2  # O_RDWR
        if call == SYS_MADVISE:
            # The kernel zeroes MADV_DONTNEED pages. Go 1.27 skips clearing
            # reused scavenged spans because it relies on that.
            if a[2] in (MADV_DONTNEED, MADV_DONTNEED_LOCKED):
                self.zero(a[0], a[1])
            return 0
        if call == SYS_READ or call in IGNORED:
            return 0
        if call in NO_FILES:
            return ENOENT
        if call == 29:  # ioctl
            return -25  # ENOTTY
        if call == 59:  # pipe2
            return EINVAL
        print(f"unsupported system call {call}", file=sys.stderr)
        return ENOSYS

    def futex(self, a):
        addr, op, value, timeout = a[0], a[1] & 127, a[2], a[3]
        if op == 0:  # FUTEX_WAIT
            if struct.unpack("<I", self.uc.mem_read(addr, 4))[0] != value & 0xFFFFFFFF:
                return EAGAIN
            self.current.wait = addr
            self.current.wake = (
                time.time() + self.read_timespec(timeout) if timeout else None
            )
            self.reschedule = True
            return 0
        woken = 0  # FUTEX_WAKE
        for t in self.threads:
            if t.wait == addr and woken < value:
                t.wait = t.wake = None
                woken += 1
        return woken

    def run(self):
        turn = 0
        while self.exit_code is None:
            now = time.time()
            for t in self.threads:
                if t.wait not in (None, "dead") and t.wake and t.wake <= now:
                    t.wait = t.wake = None
            ready = [t for t in self.threads if t.wait is None]
            if not ready:
                wakes = [t.wake for t in self.threads if t.wake and t.wait != "dead"]
                if not wakes:
                    print("deadlock: every thread waits", file=sys.stderr)
                    return EXIT_DEADLOCK
                time.sleep(max(0, min(wakes) - now))
                continue
            turn += 1
            self.current = ready[turn % len(ready)]
            if self.current.context is not None:
                self.uc.context_restore(self.current.context)
            self.reschedule = False
            try:
                self.uc.emu_start(self.current.pc, NEVER)
            except UcError as err:
                pc = self.uc.reg_read(UC_ARM64_REG_PC)
                print(f"emulation stopped at pc {pc:#x}: {err}", file=sys.stderr)
                return EXIT_FAULT
            self.current.pc = self.uc.reg_read(UC_ARM64_REG_PC)
            self.current.context = self.uc.context_save()
        return self.exit_code


if __name__ == "__main__":
    if len(sys.argv) < 2:
        sys.exit("usage: emu.py <static linux/arm64 test binary> [test flags]")
    sys.exit(Emulator(sys.argv[1], sys.argv[2:]).run())
