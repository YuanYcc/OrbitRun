// SPDX-License-Identifier: AGPL-3.0-only
package dshmanaged

import (
	"errors"
	"golang.org/x/sys/windows"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

type winChild struct {
	job  windows.Handle
	once sync.Once
	done chan struct{}
}

func (w *winChild) Done() <-chan struct{} { return w.done }
func (w *winChild) Stop() {
	w.once.Do(func() {
		_ = windows.TerminateJobObject(w.job, 1)
		<-w.done // Job termination is asynchronous. Give all members time to exit
		// before the owner removes the private wallet files; never enumerate user tasks.
		var counts struct {
			times                             [4]int64
			faults, total, active, terminated uint32
		}
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			if windows.QueryInformationJobObject(w.job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&counts)), uint32(unsafe.Sizeof(counts)), nil) != nil || counts.active == 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		_ = windows.CloseHandle(w.job)
	})
}
func startChild(r Runtime, dir string, args, env []string) (child, error) {
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return nil, e
	}
	fail := func(e error) (child, error) { windows.CloseHandle(job); return nil, e }
	lim := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	lim.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&lim)), uint32(unsafe.Sizeof(lim))); e != nil {
		return fail(e)
	}
	// Atomically put the child in this job at creation (Windows 10+); unlike a
	// start/assign race, no child can escape before assignment or on parent death.
	attrs, e := windows.NewProcThreadAttributeList(1)
	if e != nil {
		return fail(e)
	}
	defer attrs.Delete()
	const procThreadAttributeJobList = 0x0002000d
	if e = attrs.Update(procThreadAttributeJobList, unsafe.Pointer(&job), unsafe.Sizeof(job)); e != nil {
		return fail(e)
	}
	app, e := windows.UTF16PtrFromString(r.Node)
	if e != nil {
		return fail(e)
	}
	cwd, e := windows.UTF16PtrFromString(dir)
	if e != nil {
		return fail(e)
	}
	cmd, e := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{r.Node}, args...)))
	if e != nil {
		return fail(e)
	}
	sort.Slice(env, func(i, j int) bool { return strings.ToUpper(env[i]) < strings.ToUpper(env[j]) })
	block := utf16.Encode([]rune(strings.Join(env, "\x00") + "\x00\x00"))
	if len(block) > 32767 {
		return fail(errors.New("environment too long"))
	}
	var si windows.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	si.ProcThreadAttributeList = attrs.List()
	var pi windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_NO_WINDOW | windows.CREATE_UNICODE_ENVIRONMENT)
	// No inherited handles, pipes, terminal or tokenized login URL capture.
	if e = windows.CreateProcess(app, cmd, nil, nil, false, flags, &block[0], cwd, &si.StartupInfo, &pi); e != nil {
		return fail(e)
	}
	runtime.KeepAlive(&job)
	windows.CloseHandle(pi.Thread)
	c := &winChild{job: job, done: make(chan struct{})}
	go func() {
		windows.WaitForSingleObject(pi.Process, windows.INFINITE)
		windows.CloseHandle(pi.Process)
		_ = windows.TerminateJobObject(job, 0)
		close(c.done)
	}()
	return c, nil
}

func quietProbe(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
