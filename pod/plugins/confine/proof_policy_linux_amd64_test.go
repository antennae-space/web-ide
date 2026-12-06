//go:build confine_proof

package confine

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
)

// This allowlist is for the static Go test binary. It permits Go runtime threads
// but no child processes, sockets or changes to file metadata. The launcher
// can re-exec the binary once. The verifier then removes that permission.
func proofFilter(launcher bool) error {
	syscalls := []uint32{
		unix.SYS_ARCH_PRCTL, unix.SYS_GETPID, unix.SYS_GETTID,
		unix.SYS_SCHED_GETAFFINITY, unix.SYS_SCHED_YIELD, unix.SYS_FUTEX,
		unix.SYS_MMAP, unix.SYS_MUNMAP, unix.SYS_MADVISE, unix.SYS_MPROTECT,
		unix.SYS_RT_SIGACTION, unix.SYS_RT_SIGPROCMASK, unix.SYS_RT_SIGRETURN, unix.SYS_SIGALTSTACK,
		unix.SYS_CLOCK_GETTIME, unix.SYS_NANOSLEEP, unix.SYS_GETRANDOM,
		unix.SYS_EPOLL_CREATE1, unix.SYS_EPOLL_CTL, unix.SYS_EPOLL_PWAIT,
		unix.SYS_EVENTFD2, unix.SYS_FCNTL,
		unix.SYS_GETCWD, unix.SYS_OPENAT, unix.SYS_CLOSE,
		unix.SYS_FSTAT, unix.SYS_NEWFSTATAT, unix.SYS_READ, unix.SYS_WRITE,
		unix.SYS_EXIT, unix.SYS_EXIT_GROUP,
	}
	if launcher {
		syscalls = append(syscalls, unix.SYS_EXECVE, unix.SYS_SECCOMP)
	}
	const threadFlags = unix.CLONE_VM | unix.CLONE_FS | unix.CLONE_FILES |
		unix.CLONE_SIGHAND | unix.CLONE_SYSVSEM | unix.CLONE_THREAD | unix.CLONE_SETTLS
	program := []unix.SockFilter{
		stmt(ldAbs, offArch),
		jump(jeq, unix.AUDIT_ARCH_X86_64, 1, 0),
		stmt(ret, kill),
		stmt(ldAbs, offNR),
		jump(jeq, unix.SYS_CLONE, 0, 4),
		stmt(ldAbs, offArg0),
		jump(jeq, threadFlags, 0, 1),
		stmt(ret, allow),
		stmt(ret, eperm),
	}
	for _, nr := range syscalls {
		program = append(program, jump(jeq, nr, 0, 1), stmt(ret, allow))
	}
	program = append(program, stmt(ret, eperm))
	filter := unix.SockFprog{Len: uint16(len(program)), Filter: &program[0]}
	// The launcher applies the filter on the locked thread that calls exec.
	// The verifier applies the tighter filter to all threads of the new image.
	flags := uintptr(unix.SECCOMP_FILTER_FLAG_TSYNC)
	if launcher {
		flags = 0
	}
	result, _, errno := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, flags, uintptr(unsafe.Pointer(&filter)))
	if errno != 0 || result != 0 {
		return fmt.Errorf("install proof seccomp filter: result %d, errno %v", result, errno)
	}
	return nil
}
